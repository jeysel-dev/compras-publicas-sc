# Compras Públicas SC — Pipeline Analítico & Painel de Transparência

[![Painel ao vivo](https://img.shields.io/badge/Painel-contratos--sc.jeysel.dev-2563EB?style=flat-square)](https://contratos-sc.jeysel.dev)
[![dbt Docs](https://img.shields.io/badge/dbt%20Docs-Linhagem%20%26%20Cat%C3%A1logo-FF694B?style=flat-square)](https://jeysel.github.io/compras-publicas-sc/)
[![CI](https://img.shields.io/github/actions/workflow/status/jeysel/compras-publicas-sc/build-and-push.yml?branch=main&style=flat-square&label=CI)](https://github.com/jeysel/compras-publicas-sc/actions/workflows/build-and-push.yml)
[![Licença: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

Projeto end-to-end de **Analytics Engineering** que ingere dados abertos de contratos públicos do Estado de Santa Catarina ([dados.sc.gov.br](https://dados.sc.gov.br/dataset/contratos)), modela a camada analítica no **PostgreSQL** com **dbt** e disponibiliza um painel interativo de transparência em **Go (chi + Huma v2 + pgx/v5 + sqlc) + TypeScript/ECharts**.

- **Aplicação em produção:** [contratos-sc.jeysel.dev](https://contratos-sc.jeysel.dev)
- **Catálogo & Linhagem dbt:** [jeysel.github.io/compras-publicas-sc](https://jeysel.github.io/compras-publicas-sc/)
- **Fonte:** [Portal de Transparência de SC](https://www.transparencia.sc.gov.br/) — dados abertos ([dataset contratos](https://dados.sc.gov.br/dataset/contratos))
- **Cobertura:** contratos assinados a partir de **2016** ([spec 034](docs/specs/034-fronteira-cobertura-temporal-2016/spec.md))

![Painel Compras Públicas SC — Home](docs/images/home-compras-publicas.png)

---

## Arquitetura e Linhagem de Dados

```mermaid
flowchart LR
    PORTAL["Portal da Transparência SC<br/>(CSV de contratos)"] -->|"HEAD ETag + retry/timeout<br/>CLI Go (ingest) + quarentena"| RAW[("PostgreSQL<br/>raw.contratos")]
    RAW --> STG["dbt: staging<br/>stg_contratos (corte 2016+, flags)<br/>stg_dim_datas (date_spine)"]
    STG --> INT["dbt: intermediate<br/>regras de negócio, macros<br/>e agregações por dimensão"]
    INT --> DIMS[("marts: dims & facts<br/>dim_orgaos · dim_fornecedores<br/>dim_modalidades · dim_ramos<br/>dim_datas · fct_contratos<br/>fct_aditivos · fct_contratos_ramo")]
    INT --> MARTS[("marts: analíticos<br/>mart_contratos_temporal<br/>mart_escalada_custo<br/>mart_concentracao_fornecedor<br/>mart_diversidade_vencedores")]
    DIMS --> API["Go 1.26 (chi + Huma v2 + html/template)<br/>/api/v1/* (pgx/v5 + sqlc + cache TTL)"]
    MARTS --> API
    WEB["Vite + TypeScript<br/>+ ECharts 6"] -->|"embed.FS embutido<br/>imagem distroless"| API
    API --> K3S["k3s + Argo CD (GitOps)<br/>contratos-sc.jeysel.dev"]
```

| Camada | Tecnologia | Responsabilidade |
|---|---|---|
| **Ingestão** | Go 1.26 (`ingest/`, `pgx.CopyFrom`) + Bash/dbt | CLI estático (`process`, `upsert` e `gen-seed`) com validação tolerante de schema, reparo de aspas fora de RFC 4180, quarentena cumulativa e upsert transacional |
| **Warehouse** | PostgreSQL 16 (prod/CI) · 17 (dev local) | Schemas isolados (`raw`, `staging`, `intermediate`, `marts`, `control`) com índices nos marts |
| **Transformação & Qualidade** | dbt-core 1.12 (`dbt-postgres` 1.11) + `sqlfluff` | Modelagem em camadas, macros reutilizáveis (`normalizar_modalidade`, `classificar_ramo_atividade`), `vars` de outliers e testes genéricos/singulares |
| **Serving & Frontend** | Go 1.26 (`chi` + `Huma v2` + `pgx/v5` + `sqlc` + `html/template`) + Vite/TS/ECharts 6 | Binário único em imagem `distroless/static` ([medições](#medições-da-migração-para-go)) com `embed.FS`, 7 páginas analíticas, OpenAPI 3.1 automático, streaming direto de `pgx.Rows` e cache TTL thread-safe |
| **CI/CD & Deploy** | GitHub Actions + GHCR + GitHub Pages + k3s + Argo CD | `dbt build`, `sqlfluff`, `go test -race` (unitários + integração em Postgres 16 real), build TS/Vite, smoke test e publicação de `dbt docs` |

---

## Modelagem dbt & Qualidade de Dados

O núcleo analítico vive em [`dbt/`](dbt/), seguindo a arquitetura `staging → intermediate → marts`:

| Modelo | Camada | Materialização | Granularidade | Destaques |
|---|---|---|---|---|
| `stg_contratos` | Staging | `view` | 1 linha por contrato (`>= 2016`) | Tipagem, corte de cobertura oficial (2016+) e flags `fl_aditivo_inconsistente` e `fl_valor_suspeito` (parametrizada via `vars`) |
| `stg_dim_datas` | Staging | `view` | 1 linha por dia (2015–2030) | Gerado via `dbt_utils.date_spine` (sem dependência de stored procedure) |
| `int_*` (10 modelos) | Intermediate | `view` | Por órgão, fornecedor, modalidade, ramo, processo e ano/mês | Macros compartilhadas (`normalizar_modalidade`, `classificar_ramo_atividade`) e proteção de agregações monetárias contra outliers |
| `dim_orgaos` · `dim_fornecedores` · `dim_modalidades` · `dim_ramos` · `dim_datas` | Mart | `table` | 1 linha por entidade | Rankings, portes, perfis de contratação e calendário em português |
| `fct_contratos` · `fct_aditivos` · `fct_contratos_ramo` | Mart | `table` | 1 linha por contrato | Fatos enriquecidas com dimensões e índices PostgreSQL para filtros da API |
| `mart_contratos_temporal` | Mart | `table` | `(tp_recorte, ano, mês, órgão/modalidade)` | Série mensal com variação YoY (guard contra buraco de ano) e média móvel de 3 anos via `RANGE` |
| `mart_escalada_custo` | Mart | `table` | `(cod_unidade_gestora, nu_contrato)` | Métrica oficial `vl_variacao = vl_atual - vl_original` + flags de qualidade expostas como contexto |
| `mart_concentracao_fornecedor` | Mart | `table` | `(cod_unidade_gestora, id_contratado, ano_assinatura)` | Concentração de mercado por órgão e no estado, indexada para reagregação por intervalo de anos |
| `mart_diversidade_vencedores` | Mart | `table` | `(cod_unidade_gestora, nu_processo)` | Concorrência efetiva (fornecedores distintos por processo), excluindo `nu_processo` placeholder |

### Testes e Governança
- **Execução em ordem de DAG (`dbt build`):** falhas em `staging` interrompem o pipeline antes de materializar os `marts`.
- **Testes genéricos:** `not_null`, `unique`, `accepted_values` e `dbt_utils.unique_combination_of_columns` nas chaves compostas dos marts.
- **Testes singulares ([`dbt/tests/`](dbt/tests/)):** cobertura oficial `>= 2016` (`assert_stg_contratos_cobertura_oficial`), integridade de grão de processos (`assert_int_processos_grao_bate`), guard de `LAG()` sem buraco de ano (`assert_mart_contratos_temporal_lag_sem_buraco`), consistência entre recortes temporais e validação de variação de custo/diversidade.
- **Privilégio mínimo:** recomenda-se usar credenciais separadas no PostgreSQL entre o pipeline dbt (escrita nos schemas `raw`/`staging`/`intermediate`/`marts`) e a API Go (`SELECT` apenas no schema `marts`).

---

## Principais Decisões de Engenharia

| Decisão | Motivação | Referência |
|---|---|---|
| **Processamento robusto do CSV + quarentena** | O CSV real do portal contém aspas escapadas fora de RFC 4180 e colunas aditivas; o subcomando `ingest process` (Go) filtra o schema conhecido, repara linhas recuperáveis e isola o restante em quarentena | [Spec 017](docs/specs/017-validacao-schema-tolerante/spec.md) · [Spec 019](docs/specs/019-processamento-robusto-do-CSV-real/spec.md) |
| **Detecção de outliers extremos (`fl_valor_suspeito`)** | Corrige distorções de ~R$ 32,5 bi causadas por erros de digitação na fonte sem apagar registros de `raw` | [Spec 021](docs/specs/021-levantamento-outliers-valor-extremo/spec.md) |
| **Migração Evidence.dev → serving dinâmico + Vite/ECharts** | Substitui build estático por serving layer dinâmico (inicialmente FastAPI, hoje Go — ver ADR-002) com filtros de ano e cache-busting via manifest Vite | [Spec 012](docs/specs/012-eixo-frontend-biblioteca-grafico/spec.md) · [Spec 022](docs/specs/022-deploy-fastapi-frontend-k3s/spec.md) · [Spec 027](docs/specs/027-cache-busting-vite-static/spec.md) |
| **Grão anual em `mart_concentracao_fornecedor`** | Permite filtro de intervalo `ano_inicio`/`ano_fim` com recálculo exato de ranking e participação no SQL | [Spec 024](docs/specs/024-dedup-topn-sql-concentracao-fornecedor/spec.md) · [Spec 029](docs/specs/029-filtro-ano-marts-sem-coluna-ano/spec.md) |
| **Fronteira de cobertura temporal (2016+)** | Corta a cauda pré-2016 (esparsa e não auditada) em um ponto único em `stg_contratos`, preservando `raw.contratos` intacta | [Spec 034](docs/specs/034-fronteira-cobertura-temporal-2016/spec.md) |
| **Suíte de integração contra Postgres real no CI** | Garante que dbt (`seed` + `build` + testes), ingestão e API (`go test -race -tags=integration`) validam o contrato completo sem mocks | [Spec 033](docs/specs/033-suite-testes-automatizada/spec.md) |
| **Consolidação 13 → 7 páginas + agregação SQL server-side** | Unifica gráficos/tabelas por domínio (com redirects `308`), reduz payload de ~15 MB para ~1 KB, troca pizza por barra empilhada 100% e adiciona exportação CSV | [ADR-001](docs/adr/001-consolidacao-dashboard-dataviz-e-agregacao-sql.md) |
| **Atualização incremental via upsert do Portal (`upsert_csv.py` → `ingest/` Go)** | Substitui o antigo endpoint CKAN (descontinuado em 404) por upsert idempotente `(cdunidadegestora, nucontrato)` com `pgx.CopyFrom` | [Spec 039](docs/specs/039-estrategia-atualizacao-dados-portal/spec.md) · [Spec 046](docs/specs/046-cli-ingestao-go/spec.md) |
| **Migração da API e da ingestão de Python para Go 1.26 (`distroless/static`)** | Eficiência: menor uso de recursos (memória e imagem), binário compilado estático, menor superfície de ataque (distroless sem shell, non-root, `readOnlyRootFilesystem`) e mais vazão por CPU, mantendo o contrato OpenAPI 3.1 (`Huma v2`) e SQL explícito (`sqlc` + `pgx/v5`). Resultados em [Medições da migração para Go](#medições-da-migração-para-go) | [Spec 046](docs/specs/046-cli-ingestao-go/spec.md) · [Spec 047](docs/specs/047-serving-api-go/spec.md) · [ADR-002](docs/adr/002-migracao-serving-api-fastapi-para-go.md) |

### Medições da migração para Go

API em Python/FastAPI → API em Go, medidas em 12/12/2026:

- **Imagem da API:** 261,4 MB → 19,4 MB descomprimida; 89,8 MB → 6,8 MB no registry (imagens publicadas no GHCR).
- **Memória ociosa:** 46,4 MiB → 3,7 MiB (local, 30 s após subir, 1 CPU, limite de 512 MiB).
- **Pico de memória:** 104 MiB → 44 MiB sob a mesma carga local (5 endpoints, 20 conexões, 1 CPU).
- **Vazão de `escalada-custo` com 5.000 linhas:** 31 → 55 requisições/s, com p95 de 671 ms → 497 ms (carga local, 1 CPU).
- **Em produção (só a versão Go):** sem carga gerada, cada réplica usou 25 MiB durante 10 minutos (medido em `91c2bfb`; produção em `7ee6d80` difere apenas em caminho de módulo Go, links e comentários).

---

## Painel (7 Páginas)

- **Início (`/`):** 6 KPIs executivos (incluindo *Valor contratado* sem outliers e *Última atualização*), gráfico anual de evolução (2016–2026) e principais achados de concentração.
- **Série Temporal (`/serie-temporal`):** valor contratado mês a mês, variação ano a ano (YoY) e média móvel de 3 anos.
- **Aditivos (`/aditivos`):** escalada de custo anual (R$ + % médio com linha legal de 25%), com acréscimos e reduções exibidos separadamente, variação por modalidade e ranking dos **maiores aditivos de acréscimo** (Top 20 por padrão, até Top 50) com **exportação CSV**.
- **Fornecedores (`/fornecedores`):** concentração de gasto por fornecedor, estado e por órgão (Top 15 por padrão, até Top 50) + distribuição por porte.
- **Segmentos (`/segmentos`):** ranking de fornecedores por ramo de atividade (Top 15 por padrão, até Top 50) + tabela pesquisável de contratos com **exportação CSV**.
- **Órgãos (`/orgaos`):** diversidade de vencedores em barra empilhada 100% por ano (marcação da Lei 14.133/2021) + perfil e rankings de órgãos (Top 10 por padrão, até Top 50).
- **Qualidade (`/qualidade`):** ranking de órgãos por qualidade de dado (com **exportação CSV**) e metodologia completa de tratamento.

---

## Estrutura do Repositório

```text
compras-publicas-sc/
├── .github/workflows/       # CI/CD — dbt build, sqlfluff, go test -race (ingest + API), build web, GHCR e dbt docs
├── .gitattributes           # Linguist overrides (SQL detectável; docs/seeds/static ignorados)
├── postgres/                # Imagem PostgreSQL 17 local
├── dbt/
│   ├── models/              # staging/, intermediate/, marts/ + schemas YAML
│   ├── macros/              # generate_schema_name, normalizar_modalidade, classificar_ramo_atividade
│   ├── seeds/               # CSV base dos contratos + schema
│   ├── tests/               # Asserts SQL (invariantes de negócio e cobertura)
│   └── scripts/             # ingest.sh (orquestra o CLI Go + dbt)
├── ingest/                  # CLI Go 1.26 estático (process · upsert via pgx.CopyFrom · gen-seed)
├── api/                     # Serving API Go 1.26 (chi + Huma v2 + sqlc + html/template + embed.FS)
├── web/                     # Frontend Vite + TypeScript + ECharts 6 (embutido em api/webembed/static)
├── deploy/k8s/              # Deployment/Service/NetworkPolicy + overlays staging/production
└── docs/                    # Specs SDD (docs/specs/), steering (docs/steering/) e constitution
```

---

## Como Executar Localmente

### Pré-requisitos
- Docker (Desktop ou Engine)
- Node.js 22+ (apenas para iterar no frontend com `npm run dev`)
- Git

### Setup rápido (Docker Compose)
```bash
# 1. Clone e ative os githooks locais (bloqueiam dado operacional sensível em docs)
git clone https://github.com/jeysel/compras-publicas-sc.git
cd compras-publicas-sc
git config core.hooksPath .githooks

# 2. Variáveis de ambiente
cp .env.example .env

# 3. Sobe o PostgreSQL 17
docker compose up postgres -d

# 4. Pipeline dbt (deps → seed → build completo com testes)
docker compose run --rm dbt deps
docker compose run --rm dbt seed --select contratos --full-refresh
docker compose run --rm dbt build

# 5. Sobe a API + frontend (buildado dentro da imagem)
docker compose --profile api up api -d --build
# → http://localhost:8000        (páginas)
# → http://localhost:8000/docs   (OpenAPI)
```

### Testes Automatizados (Docker-first)
```bash
# Testes unitários e de integração do CLI de ingestão em Go (sem instalar Go no host)
docker compose --profile ingest-dev run --rm ingest-dev go test -v -race ./...
docker compose --profile ingest-dev run --rm ingest-dev go test -v -race -tags=integration ./internal/sink/...

# Testes unitários e de integração da API em Go (requer Postgres populado via dbt seed/build)
docker compose --profile api-dev run --rm api-dev go test -v -race -tags=integration ./...
```

### Iterar no frontend
```bash
cd web
npm ci --legacy-peer-deps
npm run dev        # Vite dev server consumindo a API em localhost:8000
npm test           # testes unitários (node --test)
npm run build      # tsc + vite build → api/webembed/static (embutido via embed.FS)
```

### Documentação do dbt e PgAdmin (opcionais)
```bash
docker compose run --rm dbt docs generate
docker compose run --rm -p 8080:8080 dbt docs serve --host 0.0.0.0 --port 8080

docker compose up pgadmin -d   # http://localhost:8080
```

---

## Metodologia de Trabalho

O repositório segue metodologia SDD (*spec-driven*): decisões de arquitetura, requisitos e mudanças de comportamento ficam registradas em [`docs/specs/`](docs/specs/) e consolidadas em [`docs/steering/compras-publicas.md`](docs/steering/compras-publicas.md), respeitando as regras de segurança de repositório público em [`docs/memory/constitution.md`](docs/memory/constitution.md).

---

## Autor & Licença

Desenvolvido por [Jeysel](https://github.com/jeysel) como projeto de portfólio em **Analytics / Data Engineering**.

- Código, modelos dbt, specs e documentação: licença **[MIT](LICENSE)**.
- Dados de contratos: [Portal de Transparência do Estado de Santa Catarina](https://dados.sc.gov.br/), publicados como dados abertos sob os termos do próprio portal.
