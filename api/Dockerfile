# ─────────────────────────────────────────────────────────────────────────────
# Compras Públicas — Serving API em Go (spec 047)
#
# Multi-stage:
#   1. node:22-slim         -> builda o frontend (web/) com Vite
#   2. golang:1.24-alpine   -> embute templates + static via embed.FS e compila
#                              binário estático (CGO_ENABLED=0)
#   3. distroless/static    -> imagem mínima (~20 MB), non-root (UID 1000),
#                              compatível com readOnlyRootFilesystem: true no k3s
#
# Contexto de build: raiz do repo (.)
# ─────────────────────────────────────────────────────────────────────────────
FROM node:22-slim AS frontend-build

WORKDIR /web
COPY web/package*.json ./
RUN npm ci --legacy-peer-deps
COPY web/ ./
RUN npm run build

# ─────────────────────────────────────────────────────────────────────────────
FROM golang:1.24-alpine AS go-build

WORKDIR /src/api
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
COPY --from=frontend-build /api/webembed/static/ ./webembed/static/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/compras-api ./cmd/api

# ─────────────────────────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12

COPY --from=go-build /out/compras-api /compras-api

USER 1000:1000
EXPOSE 8000

ENTRYPOINT ["/compras-api"]
