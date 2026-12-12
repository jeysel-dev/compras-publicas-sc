# ADR-002 — Migração da Camada de Serving e Ingestão de Python/FastAPI para Go

- **Data:** 2026-12-12
- **Status:** Aceita (validada localmente; pronta para promoção em staging/produção)
- **Specs relacionadas:** [046 — CLI de Ingestão em Go](../specs/046-cli-ingestao-go/spec.md), [047 — Serving API em Go](../specs/047-serving-api-go/spec.md), [048 — Migração Analítica para BigQuery](../specs/048-migracao-postgres-para-bigquery/spec.md)

## Contexto

A camada de serving originalmente em FastAPI + Uvicorn + Pydantic + Jinja2 (`api/`) apresentou incidente de `OOMKilled` em produção sob limite de `512Mi` ao serializar lotes de ~76k–95k linhas em `/api/v1/escalada-custo`, exigindo cursores server-side manuais e elevação do teto do pod para `1Gi` em `deploy/k8s/base/deployment.yaml`. Além disso, a imagem Docker baseada em `ubuntu:24.04` + Python + virtualenv atingia **372 MB**.

Paralelamente, a ingestão (`ingest.sh` + `process_csv.py` + `upsert_csv.py`) acumulava acoplamento em Bash/`psql` e múltiplas rotinas separadas de reparo de CSV.

## Decisão

Manter **100% do núcleo analítico em dbt-core (`dbt/`)** — padrão de mercado em Analytics Engineering — e migrar a **camada de ingestão (`ingest/`)** e a **camada de serving/SSR (`api/`)** para **Go 1.24**:

- **Router e OpenAPI 3.1:** `chi/v5` + `Huma v2` (`humachi`), mantendo `/openapi.json` automático compatível com `openapi-typescript` em `web/`.
- **Acesso a dados (híbrido):** `sqlc` + `pgx/v5` (`pgxpool`) para queries analíticas tipadas em build time + `pgx/v5` direto para streaming JSON linha a linha (`/api/v1/escalada-custo`) e filtros dinâmicos.
- **Templates e assets:** `html/template` nativo da stdlib + `embed.FS` embutindo os 7 templates e o build do Vite no binário estático (`CGO_ENABLED=0`).
- **Ingestão (`ingest/`):** binário CLI estático com subcomandos `process` e `upsert` usando `pgx.CopyFrom` e interface `Sink` desacoplada para futura extensão a GCS/BigQuery (spec 048).
- **Container de produção:** multi-stage `node:22-slim` → `golang:1.24-alpine` → `gcr.io/distroless/static-debian12` (`USER 1000:1000`, `readOnlyRootFilesystem: true`).

## Resultados Medidos Localmente (Antes vs. Depois)

| Métrica | FastAPI / Python (antes) | Go / Distroless (depois) | Variação |
|---|---|---|---|
| **Tamanho da imagem Docker (`api`)** | 372 MB | **27,5 MB** | **−92,6%** |
| **Memória RSS após streaming de 5.000 contratos** | OOM em 512Mi (teto `1Gi`) | **8,15 MiB** | **~−98%** |
| **Startup do container** | Segundos (Uvicorn + imports) | **~0,1s** | Instantâneo |
| **Limites k3s (`deployment.yaml`)** | `128Mi` req / `1Gi` limit | `32Mi` req / `256Mi` limit | **−75% de teto RAM** |
| **Binário CLI de ingestão (`CGO_ENABLED=0`)** | Python + Bash + `psql` | **8,9 MB** estático | Zero deps de runtime |

## Consequências

- **Positivas:** eliminação estrutural de risco de OOM na API, redução drástica de superfície de ataque (`distroless/static` sem shell nem package manager), builds mais rápidos no CI e paridade de contrato validada contra PostgreSQL real com `-race`.
- **Trade-offs:** manutenção do `sqlc` (`api/sql/queries/marts.sql`) quando novas colunas forem expostas nos marts; `dbt-core` permanece em Python na imagem de pipeline por ser o padrão da indústria para Analytics Engineering.
