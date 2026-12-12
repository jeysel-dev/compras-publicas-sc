# 047 — Serving API e SSR em Go (Huma v2 + pgx/v5 + sqlc + embed.FS)

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [x] em implementação  [ ] implementado  [ ] arquivado

Decisões de stack aprovadas e implementadas localmente em 2026-12-12: `chi` + `Huma v2` (`humachi`), `html/template` nativo + `embed.FS`, abordagem híbrida `pgx/v5` + `sqlc`. FastAPI removido e substituído por `api/` em Go (`27,5 MB` distroless, `8,15 MiB` RSS medidos localmente; ver `docs/adr/002-migracao-serving-api-fastapi-para-go.md`). Aguardando commit/push e validação em staging/produção para marcar `[x] implementado`.

## Resumo
Substituir a camada de serving em FastAPI + Uvicorn + Jinja2 (`api/`) por um binário único em Go com `chi` + `Huma v2` (OpenAPI 3.1 automático), `pgx/v5` (`pgxpool`), `sqlc` e `embed.FS`, preservando 100% do contrato HTTP/JSON, das 7 páginas HTML, dos 12 redirects `308` e da geração automática de tipos TypeScript do frontend.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** A API atual (`api/app/`) soma ~1.720 linhas distribuídas em 15 routers (`/api/v1/*`), 14 arquivos de schemas Pydantic, `main.py`, `db.py`, `cache.py`, `config.py`, `masking.py` e 7 templates Jinja2.
- **[V]** A API já enfrentou incidente de `OOMKilled` em produção sob teto de 512Mi ao serializar ~76k–95k linhas em `/api/v1/escalada-custo` via Pydantic (`api/app/routers/escalada_custo.py:20-30`), o que motivou streaming com cursor nomeado e elevação do teto do pod para `1Gi` em `deploy/k8s/base/deployment.yaml:38-44`.
- **[V]** O frontend (`web/package.json:11`) depende de `http://localhost:8000/openapi.json` via `openapi-typescript` para gerar `web/src/api-types.ts`.
- **[V]** O Dockerfile atual (`api/Dockerfile`) empacota `ubuntu:24.04` + Python 3 + virtualenv (~250–350 MB estimados **[E]**) rodando em `readOnlyRootFilesystem: true` e UID `1000` no k3s.
- **[V]** Toda a suíte de testes de integração (`api/tests/integration/`, 17 arquivos) valida a API contra um PostgreSQL 16 real populado pelo dbt, o que fornece uma rede de segurança objetiva para validar paridade de contrato na migração.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN qualquer um dos 15 domínios de `/api/v1/*` for requisitado, the system SHALL retornar o mesmo status HTTP, estrutura JSON, nomes de campos, regras de paginação, filtros e códigos de erro (`422` para parâmetros inválidos) da implementação FastAPI atual.
- REQ-2: WHEN `GET /openapi.json` for requisitado, the system SHALL expor uma especificação OpenAPI 3.1 gerada automaticamente a partir das structs Go (via Huma v2) compatível com `npm run generate-types` em `web/` sem quebrar `tsc` (`npm run build`).
- REQ-3: WHEN `GET /health` for requisitado, the system SHALL executar `SELECT 1` usando o `pgxpool` real com timeout de 3 segundos e responder `200 {"status":"ok"}` em caso de sucesso ou `503 {"status":"unhealthy"}` em caso de falha/timeout.
- REQ-4: WHEN qualquer uma das 7 rotas de página (`/`, `/serie-temporal`, `/aditivos`, `/fornecedores`, `/segmentos`, `/orgaos`, `/qualidade`) for requisitada, the system SHALL renderizar o template HTML correspondente via `html/template` injetando os assets com hash lidos de `static/.vite/manifest.json` (spec 027).
- REQ-5: WHEN qualquer uma das 12 URLs legadas (`/graficos/*`, `/relatorios/*`, `/metodologia`) for requisitada, the system SHALL responder `308 Permanent Redirect` para o destino consolidado da ADR-001.
- REQ-6: WHEN um asset sob `/static/assets/*` for servido, the system SHALL adicionar o header `Cache-Control: public, max-age=31536000, immutable`; assets sem hash (`/static/favicon.svg`, `/static/icons.svg`) NÃO SHALL receber `immutable`.
- REQ-7: WHEN endpoints de grande volume (`/api/v1/escalada-custo`, `/api/v1/contratos-temporal`, `/api/v1/diversidade-vencedores`) forem requisitados, the system SHALL fazer streaming linha a linha diretamente do `pgx.Rows` para o `http.ResponseWriter` (array JSON contínuo), sem acumular o result set completo em memória.
- REQ-8: WHEN endpoints de metadados e KPIs estáveis forem requisitados dentro da janela TTL configurável (padrão 300s), the system SHALL servir a resposta a partir do cache em memória thread-safe (`sync.RWMutex` + eviction por capacidade), sem consultar o Postgres.
- REQ-9: IF `static/.vite/manifest.json` estiver ausente ou sem a entrada `src/main.ts` na inicialização, the system SHALL falhar imediatamente (fail-fast) com mensagem explícita, mantendo a garantia da spec 027.

### Não-funcionais
- REQ-10: The system SHALL rodar em imagem distroless/static (`gcr.io/distroless/static-debian12:nonroot`) com tamanho final <= 40 MB e binário estático `CGO_ENABLED=0` contendo templates e assets do Vite embutidos via `embed.FS`.
- REQ-11: The system SHALL consumir <= 128 MiB de RSS sob requisição concorrente ao endpoint `/api/v1/escalada-custo` com `limit=5000`, permitindo reduzir o `limits.memory` do pod em `deploy/k8s/base/deployment.yaml` de `1Gi` para `256Mi` (ou `128Mi` após medição real).
- REQ-12: The system SHALL suportar graceful shutdown (`SIGINT`/`SIGTERM`), drenando requisições ativas e fechando `pgxpool` antes de encerrar.
- REQ-13: The system SHALL ser validado contra 100% dos cenários de contrato dos testes de integração existentes (contra Postgres 16 populado pelo dbt no CI).

## Design

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| **`chi` + `Huma v2`** para rotas `/api/v1/*` | `net/http` puro, `gin`, `echo` ou `oapi-codegen` (spec-first) | Huma v2 gera OpenAPI 3.1 + validação de query params + respostas `422` automaticamente a partir de structs Go, replicando a ergonomia do FastAPI sem manter um YAML manual |
| **`pgx/v5` (`pgxpool`) + `sqlc` (abordagem híbrida)** para queries SQL | GORM, `sqlx` ou `sqlc` puro em 100% dos endpoints | `sqlc` compila os ~12 domínios de queries analíticas diretas em código Go fortemente tipado (zero reflection); `pgx/v5` direto fica reservado aos 2–3 endpoints com SQL dinâmico ou streaming (`escalada-custo`, `fornecedor-por-segmento`), evitando truques artificiais |
| **`html/template` + `embed.FS`** | `templ` ou servir arquivos soltos no container | As 7 páginas têm lógica mínima (ECharts roda no client); `html/template` é stdlib pura e `embed.FS` simplifica deploy com `readOnlyRootFilesystem: true` |
| **Streaming JSON direto sobre `pgx.Rows`** | `json.Marshal` de slice completo | Elimina picos de alocação em respostas grandes; substitui o cursor nomeado do `psycopg3` com código mais simples e muito menor uso de RAM |
| **Camada `repository.Store` por interface** | Queries acopladas diretamente nos handlers HTTP | Permite trocar ou compor o backend de dados no futuro (ex.: Postgres local vs BigQuery/serving store da spec 048) sem reescrever handlers HTTP |
| **Migração paralela (`api-go/` → substituição de `api/`)** | Reescrever in-place na `main` | Permite rodar a mesma suíte de contrato contra FastAPI e Go lado a lado e medir benchmark real antes do cutover |

### Mapeamento de componentes (FastAPI → Go)
| FastAPI atual (`api/app/`) | Equivalente Go (`api/`) | Observação |
|---|---|---|
| `config.py` (`pydantic-settings`) | `internal/config/config.go` (`caarlos0/env` ou `os.Getenv`) | Mesmas variáveis de ambiente (`POSTGRES_*`, `CACHE_TTL_SECONDS`, `PORT`) |
| `db.py` (`psycopg_pool`) | `internal/db/pool.go` (`pgxpool.NewWithConfig`) | Pool explícito com `MaxConns`, `MinConns`, `HealthCheckPeriod` (spec 043) |
| `cache.py` (`TTLCache`) | `internal/cache/ttl.go` (`sync.RWMutex` + mapa + fila FIFO) | Thread-safe para concorrência real de goroutines |
| `masking.py` | `internal/masking/masking.go` (`regexp.MustCompile`) | Mesmas regexes de CPF mascarado na fonte e CNPJ |
| `routers/*.py` (15 módulos) | `internal/httpapi/handlers/*.go` + `internal/sqlc/` | 1 arquivo por domínio, mantendo rotas `/api/v1/*` idênticas |
| `schemas/*.py` (14 módulos) | `internal/httpapi/dto/*.go` (structs Huma v2) | Tags `json`, `query`, `minimum`, `maximum`, `enum` geram OpenAPI 3.1 |
| `templates/*.html` (Jinja2) | `webembed/templates/*.html` (`html/template`) | Sintaxe `{{ template "base" . }}` + `{{ .MainJS }}` / `{{ .MainCSS }}` |
| `main.py` (páginas, redirects, static) | `cmd/api/main.go` + `internal/httpapi/server.go` | Graceful shutdown + middleware `Cache-Control` |

### Estrutura de diretórios proposta
```text
api/
├── go.mod
├── go.sum
├── sqlc.yaml
├── Dockerfile                   # Multi-stage: node:22-slim -> golang:1.24-alpine -> distroless/static
├── cmd/
│   └── api/
│       └── main.go              # Bootstrap config, pgxpool, manifest Vite, graceful shutdown
├── sql/
│   └── queries/                 # Queries SQL por domínio (entrada do sqlc)
├── webembed/
│   ├── embed.go                 # //go:embed templates/* static/*
│   ├── templates/               # 7 páginas + base.html em html/template
│   └── static/                  # Saída do `vite build` (gerado no build)
└── internal/
    ├── cache/                   # TTLCache thread-safe + testes unitários
    ├── config/                  # Leitura e validação de env vars
    ├── db/                      # pgxpool + health check
    ├── masking/                 # Classificação CPF/CNPJ + testes unitários
    ├── sqlc/                    # Código gerado pelo sqlc
    └── httpapi/
        ├── server.go            # Router chi + Huma v2 + páginas + redirects 308 + middleware cache
        ├── dto/                 # Structs de request/response OpenAPI
        ├── handlers/            # 15 domínios /api/v1/*
        └── integration_test.go  # Testes contra Postgres real (mesmos cenários de api/tests/integration/)
```

### Componentes afetados
- `api/` — substituição do código Python pelo módulo Go (após validação em paralelo).
- `api/Dockerfile` — multi-stage `node:22-slim` → `golang:1.24-alpine` → `gcr.io/distroless/static-debian12:nonroot`.
- `web/vite.config.ts` — ajuste do `outDir` do build (se o diretório de static mudar para `api/webembed/static`).
- `deploy/k8s/base/deployment.yaml` — opcionalmente reduzir `resources.limits.memory` após benchmark comprovado em produção/staging; manter probes `/health`, porta `8000`, `readOnlyRootFilesystem: true` e `runAsNonRoot: true`.
- `.github/workflows/build-and-push.yml` — substituir job `pytest` da API por `go test -race ./...` + validação de contrato OpenAPI (`npm run generate-types` + `npm run build`).
- `docs/adr/002-migracao-serving-api-fastapi-para-go.md` — ADR a ser criado após medição real com comparativo de tamanho de imagem, RSS em pico e latência p95.

## Casos de borda
- Campos `NUMERIC` do PostgreSQL serializados como JSON → garantir compatibilidade numérica (`float64` ou `json.Number` conforme contrato atual de `api-types.ts`, evitando quebrar formatação de gráficos ECharts que esperam `number` e não `string`).
- Campos `NULL` em slices/campos opcionais → usar ponteiros (`*string`, `*float64`, `*int`) com `omitempty` somente onde o schema Pydantic atual permite omissão, preservando `null` explícito onde o frontend espera a chave presente.
- Lista vazia em endpoints de array (ex.: filtro sem resultados) → serializar como `[]` e **nunca** como `null` (em Go, slice `nil` serializa como `null` em `encoding/json` — inicializar sempre com `make([]T, 0)`).
- Query dinâmica com filtros opcionais (`cod_unidade_gestora`, `nm_modalidade`, `ano_inicio`, `ano_fim`, `q`) → evitar concatenação insegura; usar predicados parametrizados (`($1::text IS NULL OR col = $1)`) compatíveis com `sqlc` ou query builder parametrizado com testes de plano de execução (`EXPLAIN`) garantindo uso dos índices existentes (incluindo índice trigram da spec 042).
- `tp_recorte` inválido em `/api/v1/contratos-temporal` (spec 045) → enum Huma v2 (`Geral`, `Órgão`, `Modalidade`) retorna `422` automaticamente.
- Busca por texto (`q`) em `/api/v1/fornecedor-por-segmento/contratos` com caracteres especiais (`%`, `_`) → escapar wildcards antes do `ILIKE` exatamente como hoje.

## Fora do escopo
- Alterar visual, layout ou gráficos do frontend em `web/`.
- Alterar qualquer modelo dbt ou regra de negócio dos marts.
- Migrar a infraestrutura de k3s/Argo CD para Cloud Run (decisão independente; o container Go funcionará igualmente bem em ambos).
- Migrar o banco de dados para BigQuery (coberto exclusivamente na spec 048).

## Referências de código
- `api/app/main.py` — rotas de páginas, redirects `308`, health check, manifest Vite e middleware de `Cache-Control`.
- `api/app/routers/escalada_custo.py` — histórico do OOMKilled sob 512Mi e padrão de streaming atual.
- `api/app/cache.py` e `api/app/masking.py` — lógica de cache TTL e classificação de `id_contratado`.
- `api/Dockerfile` e `deploy/k8s/base/deployment.yaml` — empacotamento e limites de recursos atuais no k3s.
- `web/package.json` — script `generate-types` acoplado a `/openapi.json`.
- `api/tests/integration/` — especificação executável do contrato da API contra Postgres real.

## Ver também
- [[012-eixo-frontend-biblioteca-grafico]] — arquitetura atual de serving + frontend.
- [[027-cache-busting-vite-static]] — leitura do manifest Vite e `Cache-Control: immutable`.
- [[040-paginacao-servidor-contratos-segmento]] e [[042-indice-trgm-busca-fornecedor]] — paginação e busca trigram em segmentos.
- [[043-pool-conexoes-explicito]] — política explícita de connection pool.
- [[045-correcao-evolucao-anual-home]] — filtro `tp_recorte` em `/api/v1/contratos-temporal`.
- [[046-cli-ingestao-go]] — Fase 1 (CLI de ingestão em Go).
- [[048-migracao-postgres-para-bigquery]] — Fase 3 (Warehouse em BigQuery + GCS).
