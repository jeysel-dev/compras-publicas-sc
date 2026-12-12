# 048 — Migração do Warehouse Analítico de PostgreSQL para BigQuery (+ GCS Bronze e serving em SQLite)

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

**Sequenciamento aprovado (2026-12-12):** esta spec é a **Fase 3**. As specs **046** (CLI de ingestão em Go) e **047** (Serving API em Go) já foram concluídas e promovidas em produção (`2383a58` / `02b5097`). **Implementação adiada por decisão do dono em 2026-12-12**: a spec segue em `draft`, e nenhuma tarefa de `tasks.md` foi iniciada.

**Decisões pendentes, a resolver antes da aprovação:**
1. Leitura pública do arquivo SQLite em bucket próprio (recomendada) ou bucket privado com credencial na API.
2. Prazo de estabilidade antes de desligar o PostgreSQL de produção (proposta: 30 dias).

**Decisão de serving (2026-12-12, do dono):** em produção, BigQuery é o warehouse e a API lê um arquivo **SQLite** gerado a partir dos marts. O PostgreSQL deixa de existir em produção e fica só no ambiente local e no CI. Nenhuma otimização nova de PostgreSQL entra nesta spec.

## Resumo
Migrar o warehouse do pipeline dbt (`raw → staging → intermediate → marts`) de PostgreSQL para **Google BigQuery**, com camada Bronze imutável no **Google Cloud Storage (GCS)**. Ao fim de cada `dbt build`, exportar os marts para um arquivo **SQLite** versionado no GCS, que a API Go baixa e consulta localmente, sem acessar o BigQuery a cada visita.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** O pipeline atual usa `dbt-core 1.12` + `dbt-postgres 1.11` sobre PostgreSQL 16/17 (`dbt/profiles.yml`, `dbt/Dockerfile.pipeline`), com 2 modelos de `staging`, 10 de `intermediate`, 13 de `marts` e 6 testes singulares em `dbt/tests/`.
- **[V]** Auditoria estática em `dbt/` identificou construções específicas de PostgreSQL incompatíveis com BigQuery Standard SQL:
  1. `FILTER (WHERE ...)` em agregações (`int_contratos_por_modalidade.sql`, `int_processos.sql`, `int_contratos_por_ramo.sql` e routers da API).
  2. `regexp_replace(col, pattern, repl, 'g')` (4 argumentos) e operador `~` (`int_processos.sql`, `assert_int_processos_grao_bate.sql`, `assert_mart_diversidade_vencedores_correto.sql`).
  3. Casts abreviados `::integer`, `::date`, `::numeric` e tipos Postgres `varchar`/`bigint`/`integer` (`stg_contratos.sql`, `dim_datas.sql`, `mart_contratos_temporal.sql`, `mart_pipeline_metadata.sql`, `dbt_project.yml`).
  4. `to_char(dt_data, 'TMMonth'|'TMMon'|'TMDay')`, `extract(dow from dt_data)` e `date_trunc('month', dt_data) + interval '1 month - 1 day'` dependentes do locale `pt_BR.UTF-8` do Postgres (`dim_datas.sql`).
  5. `indexes=[...]` no bloco `config()` de 6 marts (`mart_escalada_custo`, `mart_concentracao_fornecedor`, `fct_contratos`, `mart_diversidade_vencedores`, `mart_contratos_temporal`, `fct_contratos_ramo`) e índice trigram `pg_trgm` (spec 042).
- **[V]** `dbt/macros/generate_schema_name.sql` gera nomes de schema literais (`staging`, `intermediate`, `marts`), o que no BigQuery mapeia diretamente para nomes de **datasets** no projeto GCP.
- **[E]** O volume total do dataset (~100k contratos, dezenas de MB) cabe com ampla folga no *BigQuery Free Tier* (10 GB de armazenamento ativo + 1 TB de leitura/mês), desde que haja guardrails de `maximum_bytes_billed`, particionamento/clusterização e proteção contra consultas públicas sem cache.
- **[E]** Consolidar o warehouse em BigQuery + GCS alinha o portfólio diretamente ao ecossistema Google Cloud amplamente exigido em vagas de Analytics Engineering e unifica a stack de dados com demais pipelines pessoais em BigQuery.

- **[V]** A base de produção **não é reproduzível a partir do repositório**: `raw.contratos` acumula upserts manuais (spec 030, 104.574 linhas em 2026-08-24), enquanto `dbt/seeds/contratos.csv` tem 76.041. Em 2026-12-12 a API de produção informava 82.568 contratos, e o build do CSV versionado gera 74.377. A carga inicial do BigQuery tem de partir da base de produção.
- **[V]** A carga em uso é a importação manual de um export do portal (spec 030), que grava direto no PostgreSQL de produção. Ela também precisa migrar.
- **[V]** No CSV versionado, `vloriginal`, `vlatual` e `vladitado` têm no máximo 2 casas decimais, então cabem em inteiros de centavos sem perda.
- **[V]** CPF já chega mascarado da fonte e CNPJ é exibido por decisão registrada (spec 012, `api/internal/masking`); o arquivo de serving não expõe dado além do que a API já publica.
- **[V]** Prova de conceito com `modernc.org/sqlite` (Go puro, `CGO_ENABLED=0`): binário de 6,5 MB, e busca textual com agregação em 70 mil linhas sintéticas em cerca de 7 ms na estação de desenvolvimento.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o pipeline de ingestão (`cmd/ingest`, spec 046) receber um CSV validado, the system SHALL gravar o arquivo bruto e o arquivo de quarentena em um bucket **GCS** (camada Bronze particionada por data de carga) antes de carregar para o BigQuery.
- REQ-2: WHEN o carregamento para BigQuery executar, the system SHALL carregar o CSV filtrado/normalizado em uma tabela temporária (BigQuery Load Job) e aplicar `MERGE` idempotente em `raw.contratos` pela chave composta `(cdunidadegestora, nucontrato)`, atualizando `control.pipeline_metadata` somente em caso de sucesso.
- REQ-3: WHEN `dbt build --target bq` for executado, the system SHALL materializar todos os 25 modelos (`staging`, `intermediate`, `marts`) e aprovar 100% dos testes genéricos e dos 6 testes singulares sem erros de dialeto SQL.
- REQ-4: WHEN `dim_datas` for materializada no BigQuery, the system SHALL produzir exatamente os mesmos nomes de meses e dias da semana em português (`Janeiro`..`Dezembro`, `Jan`..`Dez`, `Domingo`..`Sábado`) e a mesma convenção de `dia_semana_num` e `fl_fim_de_semana` do PostgreSQL, sem depender de locale de sistema operacional.
- REQ-5: WHEN o projeto GCP for compartilhado com outros domínios analíticos, the system SHALL suportar prefixação configurável de datasets via variável de ambiente (`BQ_DATASET_PREFIX`, ex.: `compras_publicas_marts`) controlada em `generate_schema_name.sql`.
- REQ-6: WHEN `dbt build --target dev` (PostgreSQL local/CI) for executado após a refatoração SQL, the system SHALL continuar funcionando integralmente (compatibilidade dual-target), preservando testes locais offline e CI sem custo de nuvem.
- REQ-7: WHEN `dbt build --target bq` e os testes passarem, the system SHALL exportar os marts para um arquivo SQLite, validá-lo e publicá-lo no GCS com nome imutável, atualizando o ponteiro `latest` só no fim.
- REQ-12: WHEN a API iniciar ou detectar um ponteiro novo, the system SHALL baixar o arquivo, conferir o SHA-256 e a versão do schema e trocá-lo de forma atômica, sem interromper requisições em andamento.
- REQ-13: IF o download ou a validação falhar, the system SHALL continuar servindo o último arquivo válido e registrar o erro; IF não houver nenhum arquivo válido, the system SHALL responder `503` em `/health`.
- REQ-14: The system SHALL preservar o contrato HTTP atual (`openapi.json`, rotas e formato dos valores), sem mudança no frontend.
- REQ-15: WHEN a carga inicial do BigQuery executar, the system SHALL partir de um export completo de `raw.contratos` de produção e conferir a contagem e a soma dos valores na origem e no destino.

### Não-funcionais
- REQ-8: The system SHALL configurar `maximum_bytes_billed` explícito tanto no `dbt/profiles.yml` (target `bq`, ex.: `500000000` bytes por query) quanto no exportador do arquivo de serving, bloqueando scans acidentais dispendiosos.
- REQ-9: The system SHALL substituir os `indexes` do PostgreSQL por `partition_by` e `cluster_by` nas marts maiores no BigQuery, garantindo redução mensurável de bytes escaneados nas consultas filtradas por ano, órgão, modalidade e ramo.
- REQ-10: The system SHALL autenticar no GCP sem chaves JSON estáticas em repositório ou imagem Docker (usar `gcloud auth application-default login` localmente e Workload Identity Federation no CI; no pipeline do servidor, a credencial fica no gerenciador de segredos). A API **não** usa credencial do GCP, respeitando a regra 1 de `docs/memory/constitution.md` (nenhum nome literal de projeto GCP, bucket ou service account em specs públicas).
- REQ-16: The system SHALL responder às rotas `/api/v1/*` com p95 de até 100 ms sobre o arquivo SQLite, medido no staging.
- REQ-11: The system SHALL manter paridade numérica exata (tolerância de arredondamento `<= 0,01` em médias/percentuais) entre os resultados das 13 tabelas de `marts` geradas no PostgreSQL e no BigQuery sobre o mesmo CSV de entrada.

## Design

### Decisões de arquitetura

#### 1. Estratégia de Serving: arquivo SQLite (decidida)
BigQuery é um engine OLAP: cada consulta leva de 500 ms a 2 s e consome cota. Num site público, isso traria lentidão e risco de estourar o Free Tier.

| Opção | Situação | Motivo |
|---|---|---|
| **BigQuery + arquivo SQLite na API** | **Escolhida** | Resposta local em milissegundos, cota independente do tráfego e nenhum banco para operar |
| BigQuery + DuckDB | Descartada | O driver Go normalmente exige CGO, incompatível com a imagem `distroless/static` atual |
| BigQuery + PostgreSQL existente | Descartada | Manteria em produção o banco que esta spec remove |
| BigQuery direto na API, com cache | Descartada | 1 a 2 s sem cache; a busca livre de `/segmentos` quase sempre cai fora dele |

| Aspecto do arquivo | Definição |
|---|---|
| Driver | `modernc.org/sqlite`, Go puro, conexão somente leitura |
| Geração | Subcomando `ingest export-serving`, com origem BigQuery (produção) ou PostgreSQL (local e CI) |
| Conteúdo | Só os marts e colunas que a API consulta, mais `serving_meta` (versão do schema, data da carga, contagem por tabela) |
| Valores monetários | `INTEGER` em centavos; a API formata o texto igual ao atual |
| Percentuais e médias por linha | Texto decimal já arredondado pelo dbt, sem passar por ponto flutuante |
| Datas | Texto `AAAA-MM-DD` |
| Busca por fornecedor | Coluna auxiliar em minúsculas, porque o `LIKE` do SQLite só ignora maiúsculas em ASCII |
| Publicação | `serving/marts-<data>-<sha256>.sqlite` imutável + `serving/latest.json` (nome, hash, versão do schema) |
| Leitura pela API | HTTPS simples a partir de `SERVING_MANIFEST_URL`, com verificação periódica do ponteiro |
| Ambiente local e CI | dbt em PostgreSQL → `export-serving` → API; a API tem um único código de acesso a dados |

**A confirmar na aprovação:** o objeto `serving/` fica com leitura pública, em bucket separado do Bronze (que continua privado). Recomendado, porque os dados já são públicos pela API e o pod fica sem credencial do GCP. A alternativa é um bucket privado com service account só de leitura.

**Construções das queries da API sem equivalente direto no SQLite:** `mode() WITHIN GROUP`, `percentile_cont` (ausente no driver testado; calcular a mediana com `row_number()`), `array_agg(... ORDER BY ...)[1]`, `ILIKE`, `to_char`, casts `::` e o arredondamento decimal de `round(numeric)`. O teste de paridade da T6 cobre cada uma.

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
    GCS -->|"Load Job + MERGE"| BQ_RAW[("BigQuery<br/>raw.contratos")]
    BQ_RAW --> DBT["dbt-bigquery<br/>staging → intermediate → marts<br/>(partitioned & clustered)"]
    DBT --> BQ_MARTS[("BigQuery<br/>marts.*")]
    BQ_MARTS -->|"ingest export-serving"| SQLITE["GCS: serving/<br/>arquivo SQLite + latest.json"]
    SQLITE -->|"download + SHA-256<br/>troca atômica"| SERVING["API Go (Huma v2 + embed.FS)<br/>k3s"]
    SERVING --> USER["Painel ECharts / TS<br/>contratos-sc.jeysel.dev"]
```

### Componentes afetados
- `dbt/profiles.yml` — adição do output `bq` (`type: bigquery`, `location`, `maximum_bytes_billed`, `threads: 4`) via variáveis de ambiente (`GCP_PROJECT_ID`, `BQ_LOCATION`, `BQ_DATASET_PREFIX`).
- `dbt/macros/` — atualização de `generate_schema_name.sql` (prefixo opcional de dataset) + novas macros cross-db (`regex_only_digits.sql`, `regex_matches.sql`, `dia_semana_domingo_zero.sql`).
- `dbt/models/staging/`, `dbt/models/intermediate/`, `dbt/models/marts/` — refatoração de dialeto SQL e configuração condicional de `indexes` (PG) vs `partition_by`/`cluster_by` (BQ).
- `dbt/tests/` — adaptação dos 2 testes singulares que usam `regexp_replace` e `~`.
- `dbt/Dockerfile.pipeline` — inclusão de `dbt-bigquery==1.12.*`.
- `ingest/internal/sink/` (spec 046) — implementação de `GCSSink` + `BigQuerySink` usando `cloud.google.com/go/storage` e `cloud.google.com/go/bigquery`.
- `ingest/internal/serving/` — exportador do arquivo SQLite (origens BigQuery e PostgreSQL).
- `api/internal/db/`, `api/internal/sqlc/`, `api/sql/`, `api/internal/httpapi/handlers/` — troca de `pgxpool` por SQLite; as consultas escritas à mão em `handlers.go` também mudam.
- `api/internal/config/` — saem as variáveis `POSTGRES_*`; entram `SERVING_MANIFEST_URL` e o intervalo de verificação.
- `deploy/k8s/base/` — volume `emptyDir` para o arquivo (a raiz do container é somente leitura), limite de memória revisto, saída HTTPS liberada e saída para o PostgreSQL removida.
- `dbt/models/staging/stg_contratos.sql` — hoje usa `ref('contratos')` (seed); no BigQuery, `raw.contratos` é uma tabela carregada e precisa virar `source`.
- `.github/workflows/` — manter CI padrão em Postgres (rápido e gratuito) e adicionar workflow manual/agendado (ou em push na `main`) para `dbt build --target bq` via Workload Identity Federation.

### Verificações de backlog (specs `040`–`043` em `draft`)
Ao executar esta migração, revisar o destino das quatro specs abertas em `draft`:
- **Arquivar após o corte do PostgreSQL:**
  - [[042-indice-trgm-busca-fornecedor]] — específica da extensão `pg_trgm`/GIN do PostgreSQL; a busca passa a rodar no arquivo SQLite.
  - [[043-pool-conexoes-explicito]] — específica do pool de conexões do PostgreSQL compartilhado; perde objeto com a eliminação do PostgreSQL.
- **Reavaliar já sobre o SQLite:**
  - [[040-paginacao-servidor-contratos-segmento]] — paginação server-side e `/contratos/resumo` continuam relevantes para reduzir o payload enviado ao navegador.
  - [[041-mart-kpis-resumo]] — mart de 1 linha (`marts.mart_kpis_resumo`) pode ser dispensável, porque a agregação passa a ser local; decidir com a medição da T6.

## Casos de borda
- Precisão de `NUMERIC` no BigQuery → `NUMERIC` no BigQuery tem precisão de 38 dígitos e escala fixa de 9 casas decimais; valores extremos da fonte (outliers de ~R$ 32,5 bi, spec 021) cabem com folga em `NUMERIC` (limite ~9,99 × 10²⁸).
- `dbt_utils.date_spine` no BigQuery → `stg_dim_datas.sql` usa `cast('2015-01-01' as date)`; verificar se a saída `date_day` no BigQuery retorna `DATETIME` ou `DATE` e aplicar `cast(date_day as date)` explicitamente para manter tipagem idêntica ao Postgres.
- `RANGE BETWEEN` em `mart_contratos_temporal.sql` (média móvel de 3 anos) → validar que a expressão de `ORDER BY` do window frame é numérica inteira (compatível com `RANGE` no BigQuery).
- `dbt seed` vs Load Job no BigQuery → `dbt seed` via inserção SQL em arquivos com ~100k linhas é lento no BigQuery; em produção no BigQuery a carga de `raw.contratos` SHALL ocorrer via GCS + BigQuery Load Job (em `cmd/ingest`), reservando `dbt seed` apenas para fixtures pequenas de teste/CI.
- Dataset inexistente na primeira execução → `dbt-bigquery` cria datasets automaticamente, mas a etapa de bootstrap do `cmd/ingest` deve garantir a criação idempotente dos datasets `raw` e `control` na mesma `location` configurada (`BQ_LOCATION`).
- Diferença de ordenação de `NULL` (`NULLS LAST` vs `NULLS FIRST`) → BigQuery ordena `NULL` primeiro em `ASC` e último em `DESC` (oposto ao PostgreSQL!); revisar `ORDER BY` em modelos com window functions (`LAG`, `ROW_NUMBER`, `RANK`) e explicitar `NULLS LAST` onde aplicável.

- Arquivo novo com schema incompatível com a API em execução → a API recusa pela versão do schema e mantém o anterior. Mudança de schema: publicar primeiro a API que aceita as duas versões.
- Duas réplicas atualizando em momentos diferentes → por alguns instantes podem responder com cargas diferentes; aceito, porque a carga é esporádica.
- Export do portal parcial → o `MERGE` nunca apaga o que está fora do arquivo (regra da spec 030).

## Fora do escopo
- Otimizar o PostgreSQL (índices, pool, `dbt seed`).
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
- [[042-indice-trgm-busca-fornecedor]] — índice trigram no Postgres (perde objeto com o serving em SQLite).
- [[046-cli-ingestao-go]] — CLI de ingestão que implementará `GCSSink` e `BigQuerySink`.
- [[047-serving-api-go]] — Serving API em Go que consumirá os marts.
