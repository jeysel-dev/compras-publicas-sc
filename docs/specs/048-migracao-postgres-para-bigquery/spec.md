# 048 — Migração do Warehouse Analítico de PostgreSQL para BigQuery (+ GCS Bronze)

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

**Sequenciamento aprovado (2026-12-12):** esta spec é a **Fase 3**. As specs **046** (CLI de ingestão em Go) e **047** (Serving API em Go) já foram concluídas e promovidas em produção (`2383a58` / `02b5097`). A execução desta spec será iniciada na próxima etapa para descontinuar a dependência do PostgreSQL.

## Resumo
Migrar o warehouse analítico do pipeline dbt (`raw → staging → intermediate → marts`) de PostgreSQL para **Google BigQuery** com camada Bronze imutável no **Google Cloud Storage (GCS)**, refatorando construções SQL específicas de PostgreSQL para SQL compatível com BigQuery (com suporte dual-target opcional para CI local) e definindo a estratégia de serving de baixa latência e custo controlado.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** O pipeline atual usa `dbt-core 1.9` + `dbt-postgres 1.9` sobre PostgreSQL 16/17 (`dbt/profiles.yml`, `dbt/Dockerfile.pipeline`), com 2 modelos de `staging`, 10 de `intermediate`, 13 de `marts` e 6 testes singulares em `dbt/tests/`.
- **[V]** Auditoria estática em `dbt/` identificou construções específicas de PostgreSQL incompatíveis com BigQuery Standard SQL:
  1. `FILTER (WHERE ...)` em agregações (`int_contratos_por_modalidade.sql`, `int_processos.sql`, `int_contratos_por_ramo.sql` e routers da API).
  2. `regexp_replace(col, pattern, repl, 'g')` (4 argumentos) e operador `~` (`int_processos.sql`, `assert_int_processos_grao_bate.sql`, `assert_mart_diversidade_vencedores_correto.sql`).
  3. Casts abreviados `::integer`, `::date`, `::numeric` e tipos Postgres `varchar`/`bigint`/`integer` (`stg_contratos.sql`, `dim_datas.sql`, `mart_contratos_temporal.sql`, `mart_pipeline_metadata.sql`, `dbt_project.yml`).
  4. `to_char(dt_data, 'TMMonth'|'TMMon'|'TMDay')`, `extract(dow from dt_data)` e `date_trunc('month', dt_data) + interval '1 month - 1 day'` dependentes do locale `pt_BR.UTF-8` do Postgres (`dim_datas.sql`).
  5. `indexes=[...]` no bloco `config()` de 6 marts (`mart_escalada_custo`, `mart_concentracao_fornecedor`, `fct_contratos`, `mart_diversidade_vencedores`, `mart_contratos_temporal`, `fct_contratos_ramo`) e índice trigram `pg_trgm` (spec 042).
- **[V]** `dbt/macros/generate_schema_name.sql` gera nomes de schema literais (`staging`, `intermediate`, `marts`), o que no BigQuery mapeia diretamente para nomes de **datasets** no projeto GCP.
- **[E]** O volume total do dataset (~100k contratos, dezenas de MB) cabe com ampla folga no *BigQuery Free Tier* (10 GB de armazenamento ativo + 1 TB de leitura/mês), desde que haja guardrails de `maximum_bytes_billed`, particionamento/clusterização e proteção contra consultas públicas sem cache.
- **[E]** Consolidar o warehouse em BigQuery + GCS alinha o portfólio diretamente ao ecossistema Google Cloud amplamente exigido em vagas de Analytics Engineering e unifica a stack de dados com demais pipelines pessoais em BigQuery.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o pipeline de ingestão (`cmd/ingest`, spec 046) receber um CSV validado, the system SHALL gravar o arquivo bruto e o arquivo de quarentena em um bucket **GCS** (camada Bronze particionada por data de carga) antes de carregar para o BigQuery.
- REQ-2: WHEN o carregamento para BigQuery executar, the system SHALL carregar o CSV filtrado/normalizado em uma tabela temporária (BigQuery Load Job) e aplicar `MERGE` idempotente em `raw.contratos` pela chave composta `(cdunidadegestora, nucontrato)`, atualizando `control.pipeline_metadata` somente em caso de sucesso.
- REQ-3: WHEN `dbt build --target bq` for executado, the system SHALL materializar todos os 25 modelos (`staging`, `intermediate`, `marts`) e aprovar 100% dos testes genéricos e dos 6 testes singulares sem erros de dialeto SQL.
- REQ-4: WHEN `dim_datas` for materializada no BigQuery, the system SHALL produzir exatamente os mesmos nomes de meses e dias da semana em português (`Janeiro`..`Dezembro`, `Jan`..`Dez`, `Domingo`..`Sábado`) e a mesma convenção de `dia_semana_num` e `fl_fim_de_semana` do PostgreSQL, sem depender de locale de sistema operacional.
- REQ-5: WHEN o projeto GCP for compartilhado com outros domínios analíticos, the system SHALL suportar prefixação configurável de datasets via variável de ambiente (`BQ_DATASET_PREFIX`, ex.: `compras_publicas_marts`) controlada em `generate_schema_name.sql`.
- REQ-6: WHEN `dbt build --target dev` (PostgreSQL local/CI) for executado após a refatoração SQL, the system SHALL continuar funcionando integralmente (compatibilidade dual-target), preservando testes locais offline e CI sem custo de nuvem.
- REQ-7: WHEN os marts forem atualizados no BigQuery, the system SHALL disponibilizar os dados para a camada de serving (API Go da spec 047) sem degradação perceptível de latência para o usuário final e sem risco de ultrapassar o Free Tier por tráfego público.

### Não-funcionais
- REQ-8: The system SHALL configurar `maximum_bytes_billed` explícito tanto no `dbt/profiles.yml` (target `bq`, ex.: `500000000` bytes por query) quanto em qualquer cliente BigQuery da camada de serving, bloqueando scans acidentais dispendiosos.
- REQ-9: The system SHALL substituir os `indexes` do PostgreSQL por `partition_by` e `cluster_by` nas marts maiores no BigQuery, garantindo redução mensurável de bytes escaneados nas consultas filtradas por ano, órgão, modalidade e ramo.
- REQ-10: The system SHALL autenticar no GCP sem chaves JSON estáticas em repositório ou imagem Docker (usar `gcloud auth application-default login` localmente e Workload Identity Federation / Service Account do runtime em CI e Cloud Run/k3s), respeitando a regra 1 de `docs/memory/constitution.md` (nenhum nome literal de projeto GCP, bucket ou service account em specs públicas).
- REQ-11: The system SHALL manter paridade numérica exata (tolerância de arredondamento `<= 0,01` em médias/percentuais) entre os resultados das 13 tabelas de `marts` geradas no PostgreSQL e no BigQuery sobre o mesmo CSV de entrada.

## Design

### Decisões de arquitetura

#### 1. Estratégia de Serving sobre BigQuery (Decisão Crítica)
BigQuery é um engine **OLAP** (latência típica de 500ms–2s por query e cobrança/quota por bytes escaneados), diferente de um banco OLTP como PostgreSQL. Expor queries ad-hoc ao BigQuery diretamente na internet sem proteção cria risco de latência alta e exaustão da cota gratuita.

| Opção | Arquitetura | Vantagens | Desvantagens |
|---|---|---|---|
| **A. BigQuery Warehouse + Serving Store leve (Recomendada para produção pública)** | GCS → BigQuery (`dbt-bigquery`) → pós-build exporta os 13 `marts` (~dezenas de MB) em Parquet/CSV para GCS e sincroniza para um serving store rápido (Postgres existente ou DuckDB/SQLite embutido/montado na API Go) | Latência < 10ms na API; 0 risco de estourar Free Tier por bots/tráfego; separa formalmente *Analytical Plane* (BigQuery) de *Serving Plane* (padrão *Reverse ETL / Serving Layer* de mercado) | Adiciona 1 etapa simples de sync pós-`dbt build` |
| **B. BigQuery direto na API Go + Cache TTL longo (1h–24h)** | API Go (`cloud.google.com/go/bigquery`) consulta BigQuery diretamente com `maximum_bytes_billed` e cache em memória de longa duração (invalidado apenas após execução do pipeline) | Arquitetura 100% GCP sem banco secundário; excelente para demonstrar SDK Go do BigQuery | Cold cache tem latência de 1–2s; busca livre (`q=...`) em `/segmentos` exige `SEARCH INDEX` ou cuidado contra cache miss em massa |
| **C. Migração total sem dual-target (remover Postgres)** | Apenas BigQuery em dev, CI e prod | Menos código condicional em macros dbt | CI exige credenciais GCP e consome cota a cada PR; impossibilita desenvolvimento 100% offline |

**Diretriz recomendada nesta spec:** adotar **dbt dual-target** (Postgres para dev/CI offline + BigQuery para GCP) combinado com a **Opção A** (BigQuery como Warehouse oficial + exportação dos marts para o serving store) — ou **Opção B** caso se opte por rodar a API Go no Cloud Run com cache longo e rate-limit/guardrails em endpoints de busca textual.

#### 2. Mapa de Tradução SQL (PostgreSQL → Cross-DB / BigQuery)
| Construção atual (Postgres) | Substituição compatível (BigQuery + Postgres) | Arquivos afetados |
|---|---|---|
| `sum(x) filter (where cond)` | `sum(case when cond then x end)` | `int_contratos_por_modalidade.sql`, `int_processos.sql`, `int_contratos_por_ramo.sql` (e demais `int_*`) |
| `regexp_replace(col, '[^0-9]', '', 'g')` | Macro `regex_only_digits('col')` via `adapter.dispatch` (`regexp_replace(..., 'g')` no PG; `REGEXP_REPLACE(col, r'[^0-9]', '')` no BQ) | `int_processos.sql`, `assert_int_processos_grao_bate.sql`, `assert_mart_diversidade_vencedores_correto.sql` |
| `expr ~ '^0+$'` | Macro `regex_matches(expr, pattern)` via `adapter.dispatch` (`~` no PG; `REGEXP_CONTAINS` no BQ) | `int_processos.sql`, testes singulares de processo |
| `cast(x as varchar)` / `bigint` / `integer` / `::date` | `cast(x as {{ dbt.type_string() }})`, `{{ dbt.type_bigint() }}`, `{{ dbt.type_int() }}`, `cast(x as date)` | `stg_contratos.sql`, `dim_datas.sql`, `mart_contratos_temporal.sql`, `mart_pipeline_metadata.sql` |
| `to_char(dt_data, 'TMMonth'|'TMMon'|'TMDay')` | `case extract(month from dt_data) when 1 then 'Janeiro' ... end` e `case` para dia da semana | `dim_datas.sql` |
| `extract(dow from dt_data)` (PG: 0–6 vs BQ: 1–7) | Macro `dia_semana_domingo_zero('dt_data')` (`extract(dow ...)` no PG; `extract(dayofweek ...) - 1` no BQ) | `dim_datas.sql` |
| `date_trunc('month', dt_data) + interval '1 month - 1 day'` | `cast({{ dbt.date_trunc('month', 'dt_data') }} as date)` e `{{ dbt.last_day('dt_data', 'month') }}` | `dim_datas.sql` |
| `config(indexes=[...])` | Config condicional por `target.type`: `indexes` quando `postgres`; `partition_by` + `cluster_by` quando `bigquery` | 6 marts (`fct_contratos`, `fct_contratos_ramo`, `mart_escalada_custo`, `mart_concentracao_fornecedor`, `mart_contratos_temporal`, `mart_diversidade_vencedores`) |
| `seeds` `+column_types` (`varchar`, `integer`) | Condicional por `target.type` ou uso de tabela raw carregada via GCS + Load Job (sem depender de `dbt seed` em produção no BigQuery) | `dbt/dbt_project.yml` |

#### 3. Particionamento e Clusterização no BigQuery
| Modelo Mart | `partition_by` | `cluster_by` | Justificativa |
|---|---|---|---|
| `fct_contratos` | `ano_assinatura` (range `2016..2035`, step `1`) | `cod_unidade_gestora`, `nm_modalidade`, `fl_valor_suspeito` | Filtros mais frequentes por período, órgão e flag de outlier |
| `fct_contratos_ramo` | `ano_assinatura` (range `2016..2035`, step `1`) | `ramo_atividade`, `fl_valor_suspeito`, `cod_unidade_gestora` | Página `/segmentos` filtra sempre por ramo e ano |
| `mart_escalada_custo` | `ano_assinatura` (range `2016..2035`, step `1`) | `cod_unidade_gestora`, `nm_modalidade_norm`, `fl_aditivo_inconsistente` | Página `/aditivos` filtra por ano, órgão e modalidade |
| `mart_concentracao_fornecedor` | `ano_assinatura` (range `2016..2035`, step `1`) | `cod_unidade_gestora`, `id_contratado` | Reagregação por intervalo `ano_inicio..ano_fim` e órgão |
| `mart_contratos_temporal` | `ano_assinatura` (range `2016..2035`, step `1`) | `tp_recorte`, `cod_unidade_gestora`, `nm_modalidade` | Recorte `Geral` / `Órgão` / `Modalidade` (spec 045) |
| `mart_diversidade_vencedores` | `ano_abertura` (range `2016..2035`, step `1`) | `cod_unidade_gestora`, `ds_diversidade` | Página `/orgaos` agrupa por ano e órgão |

#### 4. Arquitetura Alvo no Ecossistema Google
```mermaid
flowchart LR
    PORTAL["Portal da Transparência SC<br/>(CSV de contratos)"] --> INGEST["cmd/ingest (Go)<br/>validação, reparo e quarentena"]
    INGEST --> GCS["GCS Bucket (Bronze)<br/>raw/ + quarentena/"]
    GCS -->|Load Job + MERGE| BQ_RAW[("BigQuery<br/>raw.contratos")]
    BQ_RAW --> DBT["dbt-bigquery<br/>staging → intermediate → marts<br/>(partitioned & clustered)"]
    DBT --> BQ_MARTS[("BigQuery<br/>marts.*")]
    BQ_MARTS -->|Export Parquet / Sync<br/>ou Query com Cache TTL| SERVING["API Go (Huma v2 + embed.FS)<br/>k3s ou Cloud Run"]
    SERVING --> USER["Painel ECharts / TS<br/>contratos-sc.jeysel.dev"]
```

### Componentes afetados
- `dbt/profiles.yml` — adição do output `bq` (`type: bigquery`, `location`, `maximum_bytes_billed`, `threads: 4`) via variáveis de ambiente (`GCP_PROJECT_ID`, `BQ_LOCATION`, `BQ_DATASET_PREFIX`).
- `dbt/macros/` — atualização de `generate_schema_name.sql` (prefixo opcional de dataset) + novas macros cross-db (`regex_only_digits.sql`, `regex_matches.sql`, `dia_semana_domingo_zero.sql`).
- `dbt/models/staging/`, `dbt/models/intermediate/`, `dbt/models/marts/` — refatoração de dialeto SQL e configuração condicional de `indexes` (PG) vs `partition_by`/`cluster_by` (BQ).
- `dbt/tests/` — adaptação dos 2 testes singulares que usam `regexp_replace` e `~`.
- `dbt/Dockerfile.pipeline` — inclusão de `dbt-bigquery==1.9.*` (ou imagem dedicada `Dockerfile.pipeline.bq`).
- `ingest/internal/sink/` (spec 046) — implementação de `GCSSink` + `BigQuerySink` usando `cloud.google.com/go/storage` e `cloud.google.com/go/bigquery`.
- `.github/workflows/` — manter CI padrão em Postgres (rápido e gratuito) e adicionar workflow manual/agendado (ou em push na `main`) para `dbt build --target bq` via Workload Identity Federation.

### Verificações de backlog (specs `040`–`043` em `draft`)
Ao executar esta migração, revisar o destino das quatro specs abertas em `draft`:
- **Arquivar após o corte do PostgreSQL:**
  - [[042-indice-trgm-busca-fornecedor]] — específica da extensão `pg_trgm`/GIN do PostgreSQL; no BigQuery, a busca textual é substituída por estratégia de serving/cache ou `SEARCH INDEX`.
  - [[043-pool-conexoes-explicito]] — específica do pool de conexões do PostgreSQL compartilhado; perde objeto com a eliminação do PostgreSQL.
- **Reavaliar já sobre BigQuery:**
  - [[040-paginacao-servidor-contratos-segmento]] — paginação server-side e `/contratos/resumo` continuam relevantes para reduzir payload e bytes escaneados no BigQuery.
  - [[041-mart-kpis-resumo]] — mart de 1 linha (`marts.mart_kpis_resumo`) ganha ainda mais valor no BigQuery por evitar agregação repetida sobre `mart_escalada_custo` e reduzir custo/latência de scan.

## Casos de borda
- Precisão de `NUMERIC` no BigQuery → `NUMERIC` no BigQuery tem precisão de 38 dígitos e escala fixa de 9 casas decimais; valores extremos da fonte (outliers de ~R$ 32,5 bi, spec 021) cabem com folga em `NUMERIC` (limite ~9,99 × 10²⁸).
- `dbt_utils.date_spine` no BigQuery → `stg_dim_datas.sql` usa `cast('2015-01-01' as date)`; verificar se a saída `date_day` no BigQuery retorna `DATETIME` ou `DATE` e aplicar `cast(date_day as date)` explicitamente para manter tipagem idêntica ao Postgres.
- `RANGE BETWEEN` em `mart_contratos_temporal.sql` (média móvel de 3 anos) → validar que a expressão de `ORDER BY` do window frame é numérica inteira (compatível com `RANGE` no BigQuery).
- `dbt seed` vs Load Job no BigQuery → `dbt seed` via inserção SQL em arquivos com ~100k linhas é lento no BigQuery; em produção no BigQuery a carga de `raw.contratos` SHALL ocorrer via GCS + BigQuery Load Job (em `cmd/ingest`), reservando `dbt seed` apenas para fixtures pequenas de teste/CI.
- Dataset inexistente na primeira execução → `dbt-bigquery` cria datasets automaticamente, mas a etapa de bootstrap do `cmd/ingest` deve garantir a criação idempotente dos datasets `raw` e `control` na mesma `location` configurada (`BQ_LOCATION`).
- Diferença de ordenação de `NULL` (`NULLS LAST` vs `NULLS FIRST`) → BigQuery ordena `NULL` primeiro em `ASC` e último em `DESC` (oposto ao PostgreSQL!); revisar `ORDER BY` em modelos com window functions (`LAG`, `ROW_NUMBER`, `RANK`) e explicitar `NULLS LAST` onde aplicável.

## Fora do escopo
- Substituir `dbt-core` por Dataform (decisão explícita: manter `dbt` pelo alto valor de mercado em vagas de Analytics Engineering).
- Substituir o frontend ECharts/TypeScript por Looker Studio (pode ser adicionado como camada secundária de BI no futuro, fora desta spec).
- Migrar obrigatoriamente o deploy da API do cluster k3s para Cloud Run (a API Go da spec 047 funciona em ambos; a troca de orquestrador é decisão operacional separada).
- Registrar nomes literais de projeto GCP, bucket, service account ou outros projetos pessoais neste repositório público (proibido pela regra 1 de `docs/memory/constitution.md`).

## Referências de código
- `dbt/dbt_project.yml` e `dbt/profiles.yml` — configuração atual do projeto dbt e tipos do seed.
- `dbt/macros/generate_schema_name.sql` — geração de nomes de schema/dataset.
- `dbt/models/staging/stg_contratos.sql` e `dbt/models/staging/stg_dim_datas.sql` — casts e `date_spine`.
- `dbt/models/intermediate/int_processos.sql`, `int_contratos_por_modalidade.sql`, `int_contratos_por_ramo.sql` — usos de `FILTER (WHERE ...)` e regex Postgres.
- `dbt/models/marts/dim_datas.sql` — `to_char` dependente de locale `pt_BR.UTF-8`, `extract(dow)` e `date_trunc`.
- `dbt/models/marts/mart_contratos_temporal.sql` — `cast(null as varchar/bigint)` e window functions.
- `dbt/tests/assert_int_processos_grao_bate.sql` e `assert_mart_diversidade_vencedores_correto.sql` — regex Postgres em testes singulares.

## Ver também
- [[020-dim_datas-como-model-dbt-nao-fonte-externa]] — geração de `stg_dim_datas` via `dbt_utils.date_spine`.
- [[033-suite-testes-automatizada]] — validação de integração contra banco real no CI.
- [[042-indice-trgm-busca-fornecedor]] — índice trigram no Postgres (substituído por estratégia de serving/search no BigQuery).
- [[046-cli-ingestao-go]] — CLI de ingestão que implementará `GCSSink` e `BigQuerySink`.
- [[047-serving-api-go]] — Serving API em Go que consumirá os marts.
