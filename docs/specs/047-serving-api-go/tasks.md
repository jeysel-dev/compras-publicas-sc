# Tasks — Spec 047 (serving-api-go)

Status: [ ] draft  [x] aprovado em 12/12/2026  [x] em execução  [ ] concluído

Stack aprovada: `chi` + `Huma v2` (`humachi`), `html/template` nativo + `embed.FS`, abordagem híbrida `pgx/v5` + `sqlc`. Ambiente dev Docker-first (`golang:1.24-bookworm` + `docker-compose.yml`).

---

### T1 — Criar estrutura base de `api-go/` (`config`, `db`, `cache`, `masking`)
Nível: baixo.
Caminhos: `api-go/go.mod`, `api-go/internal/config/`, `api-go/internal/db/`, `api-go/internal/cache/`, `api-go/internal/masking/`.
Aceite: `go test -v -race ./internal/cache/... ./internal/masking/...` → `PASS`.
Parar antes de commit: sim.

### T2 — Portar `layout.html` e as 7 páginas para `html/template` + `embed.FS` + manifest Vite
Nível: baixo.
Caminhos: `api-go/webembed/embed.go`, `api-go/webembed/templates/*.html`, `api-go/internal/webpages/`.
Aceite: todas as 7 rotas (`/`, `/serie-temporal`, `/aditivos`, `/fornecedores`, `/segmentos`, `/orgaos`, `/qualidade`) renderizam HTML válido com `main_js`/`main_css` do manifest Vite.
Parar antes de commit: sim.

### T3 — Configurar `sqlc` + queries SQL dos marts e gerar `internal/sqlc/`
Nível: médio.
Caminhos: `api-go/sqlc.yaml`, `api-go/sql/schema/marts.sql`, `api-go/sql/queries/*.sql`, `api-go/internal/sqlc/*.go`.
Aceite: `sqlc generate` (via Docker `sqlc/sqlc`) gera código Go sem erros e compila com `go build ./...`.
Parar antes de commit: sim.

### T4 — Implementar os 15 domínios `/api/v1/*` com `chi` + `Huma v2` (`humachi`) + streaming `pgx/v5`
Nível: alto (paridade total de contrato HTTP/JSON/OpenAPI 3.1).
Caminhos: `api-go/internal/httpapi/dto/`, `api-go/internal/httpapi/handlers/`, `api-go/internal/httpapi/server.go`, `api-go/cmd/api/main.go`.
Aceite: `go test -v -race ./...` e `go test -v -race -tags=integration ./internal/httpapi/...` contra Postgres real → `PASS`.
Parar antes de commit: sim.

### T5 — Multi-stage Dockerfile (`distroless`), perfil `api-go` no `docker-compose.yml` e validação end-to-end
Nível: médio.
Caminhos: `api-go/Dockerfile`, `docker-compose.yml`.
Aceite:
- Imagem final `compras-publicas-api-go` <= 40 MB (`docker images`).
- Container rodando em `http://localhost:8000` com `/health` → `200 {"status":"ok"}`, todas as 7 páginas HTML, 12 redirects `308`, `/openapi.json` e 15 endpoints `/api/v1/*` validados.
Parar antes de commit: sim.
