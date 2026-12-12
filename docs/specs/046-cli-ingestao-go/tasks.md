# Tasks — Spec 046 (cli-ingestao-go)

Status: [ ] draft  [x] aprovado em 12/12/2026  [ ] em execução  [ ] concluído

Todas as tarefas rodam numa branch dedicada (`spec/046-cli-ingestao-go`), nunca direto na `main`. Nenhuma tarefa comita: comitar e dar push ficam para o usuário revisar o `git diff`/`git show` real depois que todas as tarefas terminarem.

**Nota de ambiente (verificado em 2026-12-12):** `go` não estava instalado no PATH local no momento da criação deste plano. As tarefas abaixo aceitam execução tanto com `go >= 1.24` local quanto via container `golang:1.24-alpine` (definindo `GO_CMD`).

---

### T1 — Verificar toolchain Go e inicializar módulo `ingest/`

Nível: baixo (bootstrap de módulo sem impacto no código em produção).
Caminhos: `ingest/go.mod`, `ingest/go.sum`.
Aceite:
- Criar e checar branch dedicada: `git checkout -b spec/046-cli-ingestao-go` (ou confirmar que já está nela via `git branch --show-current` → `spec/046-cli-ingestao-go`).
- Checar toolchain: `go version` (esperado: `go version go1.24...` ou superior) OU fallback Docker: `docker run --rm golang:1.24-alpine go version` → `go version go1.24...`.
  - SE nem `go` local nem `docker` estiverem disponíveis, a tarefa PARA, registra o erro exato e não tenta simular validação.
- Inicializar `ingest/go.mod` (`module github.com/jeysel/compras-publicas-sc/ingest`) e adicionar dependências mínimas: `github.com/jackc/pgx/v5` e `golang.org/x/text`.
- `cd ingest && go list -m all` → lista o módulo principal, `github.com/jackc/pgx/v5` e `golang.org/x/text` sem erros.
Parar antes de commit: sim.

---

### T2 — Implementar `ingest/internal/csvproc` (validação tolerante, reparo e quarentena)

Nível: médio (precisa reproduzir fielmente os casos de borda das specs 017 e 019).
Caminhos: `ingest/internal/csvproc/processor.go`, `ingest/internal/csvproc/processor_test.go`.
Aceite:
- Implementar:
  - Leitura de header tolerante a BOM UTF-8 (`\xef\xbb\xbf`), CRLF (`\r\n`), caixa mista e colunas extras aditivas (subconjunto case-insensitive).
  - Decodificação configurável `utf-8` / `iso-8859-1` via `golang.org/x/text/encoding/charmap`.
  - Reparo de aspas fora da RFC 4180 (`\"` → `""`) e envio de linhas irrecuperáveis para arquivo cumulativo de quarentena (`numero_linha;motivo;linha_bruta`).
  - Erro explícito se faltarem colunas obrigatórias ou se o arquivo tiver 0 linhas válidas (sem escrever saída nem quarentena).
- Portar todos os cenários de `dbt/scripts/tests/test_process_csv.py` para `processor_test.go`.
- `cd ingest && go test -v -race ./internal/csvproc/...` → `PASS` com 0 falhas e 0 data races.
Parar antes de commit: sim.

---

### T3 — Implementar `ingest/internal/normalizer` (51 colunas, tipos e deduplicação)

Nível: médio (regras de conversão de moeda pt-BR, inteiros, timestamps e deduplicação por chave composta).
Caminhos: `ingest/internal/normalizer/types.go`, `ingest/internal/normalizer/types_test.go`.
Aceite:
- Definir as 51 colunas canônicas de `EXPECTED_COLUMNS`, `NUMERIC_COLUMNS`, `INTEGER_COLUMNS`, `TIMESTAMP_COLUMNS` e chave composta `(cdunidadegestora, nucontrato)` com paridade exata a `dbt/scripts/upsert_csv.py`.
- Implementar parsers tipados (`ParseNumeric`, `ParseInteger`, `ParseTimestamp` aceitando `%Y-%m-%d %H:%M:%S`, `%Y-%m-%d`, `%d/%m/%Y %H:%M:%S`, `%d/%m/%Y`) e deduplicação em memória preservando a última ocorrência por chave composta com estatísticas (`TotalLidas`, `Reparadas`, `DuplicadasDescartadas`, `Prontas`).
- Portar todos os cenários de `dbt/scripts/tests/test_upsert_csv.py` para `types_test.go`.
- `cd ingest && go test -v -race ./internal/normalizer/...` → `PASS` com 0 falhas.
Parar antes de commit: sim.

---

### T4 — Implementar `ingest/internal/sink` (`Sink` interface + `PostgresSink` com `CopyFrom`)

Nível: alto (escreve em `raw.contratos` e `control.pipeline_metadata`; exige atomicidade transacional e idempotência).
Caminhos: `ingest/internal/sink/sink.go`, `ingest/internal/sink/postgres.go`, `ingest/internal/sink/postgres_test.go`.
Aceite:
- Definir interface `Sink` (`Bootstrap`, `Upsert`, `UpdateMetadata`) preparada para extensão futura (`GCSSink`/`BigQuerySink` na spec 048).
- Implementar `PostgresSink` com `pgx/v5`:
  - Bootstrap idempotente de `control.pipeline_metadata`.
  - Transação única: `CREATE TEMP TABLE ... ON COMMIT DROP` → carga via `tx.CopyFrom` → `INSERT INTO raw.contratos ... ON CONFLICT (cdunidadegestora, nucontrato) DO UPDATE ...` retornando contagens exatas de inseridos e atualizados.
  - Modo `DryRun`: executa toda a validação e calcula quantos registros seriam inseridos/atualizados sem efetuar commit.
  - Rollback garantido em qualquer erro; `control.pipeline_metadata` só é atualizado após commit bem-sucedido.
- Teste de integração contra Postgres local (`docker compose up postgres -d`):
  - `cd ingest && POSTGRES_HOST=localhost ... go test -v -race -tags=integration ./internal/sink/...` → `PASS` comprovando: (a) primeira carga insere N linhas, (b) reexecução é idempotente com 0 duplicatas, (c) `--dry-run` não altera contagem da tabela, (d) erro simulado faz rollback completo.
  - SE o Postgres local não estiver acessível, a tarefa PARA e registra o erro exato de conexão.
Parar antes de commit: sim.

---

### T5 — Implementar CLI `ingest/cmd/ingest/main.go`

Nível: médio (interface CLI, flags, exit codes e logging estruturado).
Caminhos: `ingest/cmd/ingest/main.go`, `ingest/cmd/ingest/main_test.go`.
Aceite:
- Implementar subcomandos:
  - `ingest process <seed_file> <downloaded_file> <output_file>` (lê `QUARANTINE_FILE` do ambiente).
  - `ingest upsert <caminho_csv> [--dry-run] [--yes] [--encoding iso-8859-1|utf-8]` (lê `POSTGRES_*` do ambiente).
- Logs estruturados via `log/slog` contendo total lido, válidas, reparadas, quarentena, inseridas e atualizadas.
- Exit code `0` em sucesso (inclusive com linhas em quarentena) e `1` em erro de schema/arquivo/banco.
- `cd ingest && go test -v -race ./...` → `PASS` em todos os pacotes.
Parar antes de commit: sim.

---

### T6 — Validar build estático e paridade Python vs Go

Nível: médio (prova de que o binário Go produz exatamente o mesmo resultado que os scripts Python atuais).
Caminhos: nenhum arquivo de código (apenas comandos de validação; arquivos temporários apenas em `/tmp`).
Aceite:
- Build estático Linux:
  `cd ingest && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /tmp/ingest ./cmd/ingest` → exit code `0`, `file /tmp/ingest` mostra `statically linked` e tamanho <= 20 MB.
- Comparação de saída `process`: rodar `python3 dbt/scripts/process_csv.py ... /tmp/out_py.csv` e `/tmp/ingest process ... /tmp/out_go.csv` sobre fixture real/de teste → `diff -u /tmp/out_py.csv /tmp/out_go.csv` retorna vazio (exit code `0`).
- Comparação de saída `upsert --dry-run`: rodar `upsert_csv.py --dry-run` e `/tmp/ingest upsert --dry-run` → contagens de `total_lidas`, `reparadas`, `duplicadas_descartadas` e `prontas` idênticas.
Parar antes de commit: sim.

---

### T7 — Integrar em `dbt/Dockerfile.pipeline` e CI (`.github/workflows/build-and-push.yml`)

Nível: médio (altera pipeline de build Docker e workflow de CI; scripts Python permanecem intactos em paralelo até validação em staging/produção).
Caminhos: `dbt/Dockerfile.pipeline`, `.github/workflows/build-and-push.yml`.
Aceite:
- Adicionar stage `FROM golang:1.24-alpine AS ingest-build` em `dbt/Dockerfile.pipeline` compilando `/usr/local/bin/ingest` e copiando o binário para a imagem final do dbt (sem remover `scripts/*.py` ainda).
- `docker build -f dbt/Dockerfile.pipeline -t compras-publicas-pipeline:spec046 .` → sucesso; `docker run --rm --entrypoint /usr/local/bin/ingest compras-publicas-pipeline:spec046 --help` exibe os subcomandos `process` e `upsert`.
- Adicionar job `ingest-go-test` em `.github/workflows/build-and-push.yml` rodando `go test -race ./...` (unitários + integração no service container Postgres 16).
Parar antes de commit: sim.

---

### T8 — Encerrar a execução e relatar (sem commit)

Nível: baixo.
Caminhos: nenhum.
Aceite:
- `git status --porcelain` lista exatamente os arquivos esperados pelas tarefas anteriores (`ingest/`, `dbt/Dockerfile.pipeline`, `.github/workflows/build-and-push.yml`).
- `git diff --stat` anexado ao relatório final para revisão humana.
- Nenhum `git commit` executado.
Parar antes de commit: sim — ponto de parada definitivo.

---

## Depois das tarefas

1. Usuário revisa `git diff`/`git show` real na branch `spec/046-cli-ingestao-go`.
2. Usuário decide comitar/dar push ou pedir ajustes.
3. Após validação em staging/produção, atualizar Status de `docs/specs/046-cli-ingestao-go/spec.md` para `[x] implementado` e iniciar a geração de `tasks.md` da **Spec 047 (Serving API em Go)**.
