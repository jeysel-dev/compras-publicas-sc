# 046 — CLI de Ingestão e Upsert em Go (`cmd/ingest`)

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [x] em implementação  [ ] implementado  [ ] arquivado

Implementada e validada localmente em Docker (`go test -v -race ./...` + `-tags=integration` contra Postgres real em 2026-12-12). Aguardando commit/push e validação em staging/produção para promover status para `[x] implementado`.

## Resumo
Substituir o conjunto `ingest.sh` + `process_csv.py` + `upsert_csv.py` por um único binário CLI tipado em Go (`cmd/ingest`) com suporte a reparo/quarentena de CSV, upsert idempotente via `pgx/v5` (`COPY` + staging table) e testes unitários/integração nativos.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** A ingestão atual está fragmentada em três artefatos (`dbt/scripts/ingest.sh` com 211 linhas, `dbt/scripts/process_csv.py` com 163 linhas e `dbt/scripts/upsert_csv.py` com 433 linhas — total ~807 linhas).
- **[V]** O endpoint CKAN original foi substituído por atualização incremental via export CSV do portal (`transparencia.sc.gov.br/contratos`) com upsert idempotente na chave composta `(cdunidadegestora, nucontrato)` (specs 030 e 039).
- **[V]** O CSV real do portal contém aspas escapadas fora da RFC 4180 (`\"` em vez de `""`), variação de encoding (`utf-8` vs `iso-8859-1`), diferenças de CRLF/LF e colunas aditivas que exigem validação tolerante de schema (specs 017 e 019).
- **[V]** `dbt/Dockerfile.pipeline` instala `curl`, `postgresql-client` (`psql`), `python3` e `dbt-core`/`dbt-postgres` em `ubuntu:24.04` para orquestrar a ingestão.
- **[E]** Um binário Go único elimina dependências de shell (`bash`/`curl`/`psql`), reduz drasticamente o tempo de parse/carga com `pgx.CopyFrom` e serve como Fase 1 (menor risco) da adoção de Go no repositório sem alterar a API em produção.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN executado com o subcomando `process`, the system SHALL ler um CSV bruto delimitado por `;`, validar a presença case-insensitive de todas as colunas esperadas (subconjunto tolerante a colunas extras), reparar aspas escapadas `\"` → `""`, filtrar para o schema conhecido e gravar linhas irrecuperáveis em arquivo cumulativo de quarentena sem abortar a execução.
- REQ-2: WHEN executado com o subcomando `upsert <arquivo.csv>`, the system SHALL validar header e linhas, normalizar tipos numéricos/datas, carregar em tabela temporária via protocolo `COPY` (`pgx.CopyFrom`) e executar `INSERT ... ON CONFLICT (cdunidadegestora, nucontrato) DO UPDATE` dentro de uma transação atômica.
- REQ-3: IF o CSV de entrada tiver 0 linhas válidas ou faltar qualquer coluna obrigatória do schema esperado, the system SHALL retornar exit code `1` sem alterar `raw.contratos`, `seeds/contratos.csv` nem `control.pipeline_metadata`.
- REQ-4: WHEN a flag `--dry-run` for passada ao `upsert`, the system SHALL executar toda a validação, parse e relatório de contagens (inseridos/atualizados/quarentena) sem efetuar escrita no banco.
- REQ-5: WHEN a flag `--encoding` for informada (`utf-8` ou `iso-8859-1`), the system SHALL decodificar o arquivo de entrada usando `golang.org/x/text/encoding/charmap` ou UTF-8 nativo, removendo `\r` de finais de linha CRLF.
- REQ-6: WHEN o subcomando `upsert` concluir com sucesso (fora de `--dry-run`), the system SHALL atualizar `control.pipeline_metadata` de forma idempotente (criando schema/tabela no bootstrap se ausentes).
- REQ-7: WHEN executado com `INGEST_TEST_SOURCE_OVERRIDE` (ou flag `--source`), the system SHALL usar o arquivo local informado em vez de realizar download HTTP, preservando o fluxo de testes locais e de CI.

### Não-funcionais
- REQ-8: The system SHALL compilar como binário estático Linux (`CGO_ENABLED=0`) sem dependência de runtime Python ou `psql` para as etapas de parse, validação e upsert.
- REQ-9: The system SHALL processar e carregar um lote de 100.000 linhas em menos de 10 segundos em ambiente local (PostgreSQL 16/17) utilizando streaming (`bufio.Scanner`/`csv.Reader`) sem carregar o arquivo inteiro em memória.
- REQ-10: The system SHALL possuir cobertura de testes automatizados (`go test ./...`) equivalente ou superior à suíte existente em `dbt/scripts/tests/`, cobrindo todos os casos de borda das specs 017, 019, 030 e 039.
- REQ-11: The system SHALL manter logs estruturados (`log/slog`) com contagens exatas: total lido, válidas, reparadas, quarentena, inseridas e atualizadas.

## Design

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Binário CLI em Go (`ingest/`) com subcomandos (`process`, `upsert`, `sync`) usando `flag`/stdlib ou `cobra` | Manter `ingest.sh` + scripts Python | Elimina fragilidades de Bash/`psql` (`:'var'`, `\r`, quoting), ganha tipagem estática, streaming real e `go test` unificado |
| Driver `github.com/jackc/pgx/v5` com `CopyFrom` para tabela `TEMP` + `MERGE`/`ON CONFLICT` | `database/sql` + `lib/pq` com `INSERT` linha a linha | `pgx/v5` é o driver padrão moderno em Go para Postgres; `CopyFrom` é ordens de magnitude mais rápido que `INSERT` em lote |
| Manter `dbt-core` para `dbt build` (invocado após o binário Go ou como etapa seguinte no job) | Reescrever transformações SQL em Go | Preserva 100% do valor de Analytics Engineering (DAG dbt, testes genéricos/singulares, macros e dbt Docs) |
| Decodificação explícita via `golang.org/x/text/encoding/charmap` | Conversão externa com `iconv` | Zero dependência de binários de SO; comportamento determinístico entre Linux local, CI e container |
| Interface `Sink` abstrata (`PostgresSink` agora; futuro `BigQuerySink`/`GCSSink` na spec 048) | Acoplar parse diretamente ao SQL do Postgres | Prepara o terreno para a spec 048 sem retrabalho no parser/reparador de CSV |

### Estrutura de diretórios proposta
```text
ingest/
├── go.mod
├── go.sum
├── cmd/
│   └── ingest/
│       └── main.go              # Entrypoint CLI (subcomandos: process, upsert)
└── internal/
    ├── csvproc/
    │   ├── processor.go         # Validação tolerante de header, reparo \" -> "", quarentena
    │   └── processor_test.go    # Port dos cenários de dbt/scripts/tests/
    ├── normalizer/
    │   ├── types.go             # Parse de datas, decimais (pt-BR/en-US), inteiros
    │   └── types_test.go
    └── sink/
        ├── sink.go              # Interface Loader/Upserter (desacopla Postgres de futuro BQ)
        ├── postgres.go          # Bootstrap control.pipeline_metadata + CopyFrom + upsert
        └── postgres_test.go     # Teste de integração contra Postgres real
```

### Componentes afetados
- `ingest/` — novo módulo Go contendo o CLI e pacotes internos.
- `dbt/Dockerfile.pipeline` — adiciona multi-stage build com `golang:1.24-alpine` copiando apenas o binário `/usr/local/bin/ingest` para a imagem do dbt; remove `postgresql-client` e `curl` se o subcomando `sync` absorver o download HTTP.
- `.github/workflows/build-and-push.yml` — adiciona job `ingest-go-test` (`go test -race ./...`) e integração contra o service container Postgres 16.
- `dbt/scripts/process_csv.py`, `dbt/scripts/upsert_csv.py`, `dbt/scripts/ingest.sh` — mantidos durante a transição em paralelo e removidos somente após validação completa em staging/produção.

## Casos de borda
- Linha com aspas escapadas `\"` fora da RFC 4180 → reparada para `""` e contabilizada em `reparadas`; se ainda assim quebrar o número de colunas, enviada para quarentena com motivo registrado.
- Header com colunas extras (aditivas) e caixa mista (`CdUnidadeGestora`) → aceito; apenas o subconjunto das 51 colunas conhecidas é extraído na ordem canônica.
- Arquivo com CRLF (`\r\n`) ou BOM UTF-8 (`\xef\xbb\xbf`) → normalizado silenciosamente antes da comparação de header.
- Reexecução do mesmo CSV (`upsert` repetido) → idempotente; 0 duplicatas em `raw.contratos` pela chave `(cdunidadegestora, nucontrato)`.
- Falha no meio do `upsert` (ex.: perda de conexão com Postgres) → rollback completo da transação; `control.pipeline_metadata` não é atualizado.
- Campo `objeto` ou `resumo` com quebras de linha embutidas dentro de aspas → tratado corretamente pelo parser ou isolado em quarentena sem corromper linhas subsequentes.

## Fora do escopo
- Substituir o `dbt-core` ou qualquer modelo SQL em `dbt/models/`.
- Alterar o contrato da API ou frontend (coberto na spec 047).
- Carga direta no GCS/BigQuery (coberta na spec 048; aqui criamos apenas a interface `Sink` para facilitar a extensão).

## Referências de código
- `dbt/scripts/ingest.sh` — fluxo atual de bootstrap, ETag, validação e chamada do dbt.
- `dbt/scripts/process_csv.py` — lógica de reparo de aspas e quarentena cumulativa.
- `dbt/scripts/upsert_csv.py` — lista das 51 colunas esperadas, tipagem numérica e lógica de upsert idempotente.
- `dbt/Dockerfile.pipeline` — imagem atual do job de ingestão.

## Ver também
- [[017-validacao-schema-tolerante]] — regra de subconjunto case-insensitive no header.
- [[019-processamento-robusto-do-CSV-real]] — reparo de aspas fora de RFC 4180 e quarentena.
- [[030-ingestao-manual-upsert]] — upsert idempotente em `raw.contratos`.
- [[039-estrategia-atualizacao-dados-portal]] — transição do CKAN para export do portal.
- [[047-serving-api-go]] — Fase 2 da migração para Go (camada de serving/API).
- [[048-migracao-postgres-para-bigquery]] — Fase 3 (extensão do warehouse para BigQuery + GCS).
