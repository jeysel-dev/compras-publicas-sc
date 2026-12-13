# ADR-002 — Migração da Camada de Serving e Ingestão de Python/FastAPI para Go

- **Data:** 2026-12-12
- **Status:** Aceita e implantada em produção (2026-12-12 — k3s + Argo CD, 2 réplicas). Imagem, memória, startup e vazão foram medidos em ambiente local; o consumo do pod foi medido em produção (ver [Resultados medidos](#resultados-medidos-antes-vs-depois))
- **Specs relacionadas:** [046 — CLI de Ingestão em Go](../specs/046-cli-ingestao-go/spec.md), [047 — Serving API em Go](../specs/047-serving-api-go/spec.md), [048 — Migração Analítica para BigQuery](../specs/048-migracao-postgres-para-bigquery/spec.md)

## Contexto

A camada de serving era FastAPI + Uvicorn + Pydantic + Jinja2 (`api/`), numa imagem baseada em `ubuntu:24.04` + Python + virtualenv. A ingestão (`ingest.sh` + `process_csv.py` + `upsert_csv.py`) acumulava acoplamento em Bash/`psql` e múltiplas rotinas separadas de reparo de CSV.

A motivação da migração é a **eficiência do Go**:

- menor uso de recursos (memória e tamanho de imagem);
- binário compilado estático, sem interpretador nem dependências de runtime;
- menor superfície de ataque: imagem distroless sem shell, execução non-root e `readOnlyRootFilesystem`;
- mais vazão por CPU.

### Histórico: OOM de 21/08/2026

Em 21/08/2026 a API em Python sofreu `OOMKilled` em produção, sob limite de `512Mi`, ao serializar o volume completo de `/api/v1/escalada-custo`. O limite foi elevado para `1Gi` (`be4af42`) e a causa foi corrigida **ainda em Python**, com cursor server-side e streaming (`0e956b7`), meses antes desta migração. O incidente fica registrado como histórico e **não motivou** a migração.

## Decisão

Manter **100% do núcleo analítico em dbt-core (`dbt/`)** — padrão de mercado em Analytics Engineering — e migrar a **camada de ingestão (`ingest/`)** e a **camada de serving/SSR (`api/`)** para **Go 1.26** (implementação inicial em Go 1.24, atualizada para 1.26 em `72d15ac`):

- **Router e OpenAPI 3.1:** `chi/v5` + `Huma v2` (`humachi`), mantendo `/openapi.json` automático compatível com `openapi-typescript` em `web/`.
- **Acesso a dados (híbrido):** `sqlc` + `pgx/v5` (`pgxpool`) para queries analíticas tipadas em build time + `pgx/v5` direto para streaming JSON linha a linha (`/api/v1/escalada-custo`) e filtros dinâmicos.
- **Templates e assets:** `html/template` nativo da stdlib + `embed.FS` embutindo os 7 templates e o build do Vite no binário estático (`CGO_ENABLED=0`).
- **Ingestão (`ingest/`):** binário CLI estático com subcomandos `process` e `upsert` usando `pgx.CopyFrom` e interface `Sink` desacoplada para futura extensão a GCS/BigQuery (spec 048).
- **Container de produção:** multi-stage `node:22-slim` → `golang:1.26-alpine` → `gcr.io/distroless/static-debian12` (`USER 1000:1000`, `readOnlyRootFilesystem: true`).

## Resultados Medidos (Antes vs. Depois)

Medido em **12/12/2026**, localmente, com as imagens publicadas no GHCR, 1 CPU e limite de 512 MiB; produção: `kubectl top`, sem carga gerada.

### Ambiente local

Imagens publicadas no GHCR pelo CI (Python `574e606`, Go `91c2bfb`), executadas na máquina de desenvolvimento com os mesmos limites (1 CPU, 512 MiB, sem swap) e o mesmo dump do PostgreSQL. Não são os limites de produção. MB = 10⁶ bytes; MiB = 2²⁰ bytes.

| Métrica | Python / FastAPI (antes) | Go / distroless (depois) | Variação |
|---|---|---|---|
| Imagem da API, descomprimida | 261,4 MB | 19,4 MB | −92,6% |
| Imagem da API, comprimida no registry | 89,80 MB | 6,76 MB | −92,5% |
| Memória ociosa, 30 s após subir (mediana de 3) | 46,4 MiB | 3,7 MiB | −91,9% |
| Pico de memória sob carga (5 endpoints, 20 conexões; mediana de 3) | 104,3 MiB | 43,9 MiB | −57,9% |
| Startup até o primeiro 200 em `/health` (média de 5) | 0,438 s | 0,162 s | −63,0% |

Vazão com 20 conexões simultâneas, 20 s por endpoint (mediana de 3 rodadas). Com 1 CPU o servidor fica saturado, então o p95 inclui fila e não representa uma requisição isolada:

| Endpoint | req/s (antes → depois) | p95 em ms (antes → depois) |
|---|---|---|
| `/` | 4.892 → 19.441 | 4,38 → 1,35 |
| `/api/v1/kpis-resumo` (resposta em cache) | 5.922 → 62.413 | 3,60 → 0,37 |
| `/api/v1/escalada-custo/resumo` | 81 → 185 | 252,83 → 122,68 |
| `/api/v1/concentracao-fornecedor?top_n=10` | 53 → 118 | 384,81 → 184,67 |
| `/api/v1/escalada-custo?limit=5000` | 31 → 55 | 670,64 → 496,50 |

O ganho depende do endpoint: de 1,8× a 10,5× em requisições por segundo, com o maior valor em resposta servida do cache.

### Produção (só a versão Go)

Sem carga gerada, cada uma das 2 réplicas usou **25 MiB** durante 10 minutos (`kubectl top pod`, 21 amostras, 12/12/2026, versão `91c2bfb`). É o valor dessa janela, não um teto: o consumo varia com o tempo de vida do pod e com o tráfego. O consumo da versão Python em produção **não foi medido**, portanto não há comparação antes × depois em produção.

**Equivalência de versão (`91c2bfb` medido × `7ee6d80` em produção):** após a transferência do repositório para `jeysel/compras-publicas-sc` (12/12/2026), produção passou a rodar `7ee6d80` em vez do `91c2bfb` medido acima. O diff entre os dois SHAs altera apenas o caminho de módulo/imports Go, links e comentários — nenhuma dependência, `Dockerfile`, lógica da API ou limite de recurso mudou (+35 bytes na imagem comprimida no GHCR). Os resultados acima permanecem válidos para a versão em produção.

Configuração do pod (valores declarados, **não** consumo): antes, requests de 100m/128Mi e limits de 250m/1Gi; depois, requests de 50m/32Mi e limits de 250m/256Mi.

### Evidência técnica: cenário do OOM reproduzido

Reprodução local com limite de 512 MiB, 1 CPU, 74.377 linhas reais e 5 requisições simultâneas, com o teto de 5.000 linhas do endpoint **removido nas cópias de teste**:

| Versão | Rodadas com `OOMKilled` | Pico de memória |
|---|---|---|
| Python da época do incidente (`be4af42`, sem streaming) | 3 de 3 | 512 MiB (o próprio limite) |
| Python com streaming (`574e606`, última versão em Python) | 0 de 3 | até 106 MiB |
| Go (`91c2bfb`) | 0 de 3 | até 30 MiB |

A correção em Python já resolvia o OOM; a versão em Go atende o mesmo cenário com pico menor.

## Consequências

- **Positivas:** imagem e consumo de memória menores e mais vazão por CPU nas condições medidas acima; menor superfície de ataque (`distroless/static` sem shell nem package manager, non-root, `readOnlyRootFilesystem`); binário estático sem dependências de runtime; e paridade de contrato validada contra PostgreSQL real com `-race`.
- **Trade-offs:** manutenção do `sqlc` (`api/sql/queries/marts.sql`) quando novas colunas forem expostas nos marts; `dbt-core` permanece em Python na imagem de pipeline por ser o padrão da indústria para Analytics Engineering.
