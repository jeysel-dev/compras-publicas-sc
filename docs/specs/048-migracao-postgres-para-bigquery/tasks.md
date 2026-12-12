# Tasks — Spec 048 (migracao-postgres-para-bigquery)

Status: [x] draft  [ ] aprovado em DD/MM/AAAA  [ ] em execução  [ ] concluído

**Adiada pelo dono em 12/12/2026: não iniciar sem aprovação desta lista.**

Commit, push, merge e qualquer escrita na nuvem ou em produção são autorizados pelo dono,
fora destas tarefas. T1 não depende de credencial do GCP; T2 a T5 dependem. T6 pode ser feita
com origem PostgreSQL, em paralelo a T2–T5, porque o exportador aceita as duas origens.

---

### T1 — [ ] Macros e SQL compatíveis com os dois bancos

Nível: médio (um erro de tradução muda número sem falhar).
Caminhos: `dbt/macros/`, `dbt/models/`, `dbt/tests/`.
Aceite:
- `dbt build` em PostgreSQL → `PASS=136 ERROR=0`.
- Hash de todas as linhas das 26 relações antes e depois → igual.
- `grep -rnE 'filter \(where|::(date|integer|numeric)|to_char' dbt/models dbt/tests -i` → só dentro de ramos por `target.type`.
Parar antes de commit: sim.

### T2 — [ ] Target `bq` e imagem com `dbt-bigquery`

Nível: médio.
Caminhos: `dbt/profiles.yml`, `dbt/dbt_project.yml`, `dbt/Dockerfile.pipeline`, `dbt/macros/generate_schema_name.sql`.
Aceite:
- `dbt debug --target bq` → `All checks passed!`.
- `maximum_bytes_billed` presente no target `bq`.
- SE faltar credencial ou projeto GCP, PARAR e pedir ao dono; não criar recurso na nuvem por conta própria.
Parar antes de commit: sim.

### T3 — [ ] `GCSSink` e `BigQuerySink` no CLI

Nível: alto (grava a base oficial).
Caminhos: `ingest/`.
Aceite:
- `go test -race ./...` → `ok`.
- Mesmo CSV carregado duas vezes → mesma contagem em `raw.contratos`.
- CSV parcial → nenhuma linha fora do arquivo é apagada ou alterada.
Parar antes de commit: sim.

### T4 — [ ] Carga inicial a partir da produção

Nível: alto (base não reproduzível pelo repositório).
Caminhos: nenhum arquivo; execução autorizada pelo dono.
Aceite:
- `count(*)` e somas de `vloriginal`, `vlatual` e `vladitado` na origem e no BigQuery → iguais.
- Export bruto guardado no Bronze antes do `MERGE`.
- SE houver qualquer diferença, PARAR; o PostgreSQL de produção não é alterado nesta tarefa.
Parar antes de commit: sim.

### T5 — [ ] Paridade dos marts entre PostgreSQL e BigQuery

Nível: alto.
Caminhos: `dbt/`.
Aceite:
- `dbt build --target bq` → 0 erros.
- 13 marts comparados sobre a mesma base: contagens iguais e diferença de até 0,01 em médias e percentuais.
- Nomes de meses e dias em `dim_datas` → iguais.
Parar antes de commit: sim.

### T6 — [ ] Exportador SQLite e API lendo o arquivo

Nível: alto (troca toda a camada de dados da API).
Caminhos: `ingest/internal/serving/`, `api/`, `.github/workflows/build-and-push.yml`.
Aceite:
- `CGO_ENABLED=0 go build ./...` em `api` e `ingest` → código 0.
- `openapi.json` antes e depois → idêntico.
- Todas as rotas `/api/v1/*`, com e sem filtros, comparadas com a API atual sobre a mesma base → respostas iguais, salvo diferença listada e aceita pelo dono.
- Arquivo corrompido ou de outra versão → API mantém o anterior; sem arquivo → `/health` `503`.
- `grep -rn pgx api --include='*.go'` → vazio.
Parar antes de commit: sim.

### T7 — [ ] Staging com SQLite

Nível: alto.
Caminhos: `deploy/k8s/base/`, `deploy/k8s/overlays/staging/`.
Aceite:
- Pod `Ready`, com raiz somente leitura e sem variáveis `POSTGRES_*`.
- p95 das rotas `/api/v1/*` → até 100 ms.
- Publicar arquivo novo → a API troca sem reiniciar e sem erro nas requisições.
Parar antes de commit: sim.

### T8 — [ ] Importação manual gravando no BigQuery

Nível: alto.
Caminhos: `dbt/scripts/`; a parte do servidor fica no repositório de infra privado.
Aceite:
- Importação de um export real → contagem de novos e atualizados exibida antes da confirmação.
- Ao fim, `latest.json` novo e a data da carga atualizada no site.
Parar antes de commit: sim.

### T9 — [ ] Corte em produção

Nível: alto; exige confirmação do dono.
Caminhos: `deploy/k8s/overlays/production/`.
Aceite:
- `/health`, as 7 páginas e `/api/v1/kpis-resumo` → `200`, com os mesmos totais de antes do corte.
- Rollback testado em staging: voltar a imagem anterior com o PostgreSQL ainda ativo.
Parar antes de commit: sim.

### T10 — [ ] Desligar o PostgreSQL de produção deste projeto

Nível: alto (irreversível sem backup).
Caminhos: repositório de infra privado; `docs/specs/042*`, `docs/specs/043*`.
Aceite:
- Só depois do prazo de estabilidade definido na aprovação (proposta: 30 dias) e de um backup final restaurado com sucesso.
- Specs 042 e 043 arquivadas; README e steering atualizados.
Parar antes de commit: sim.
