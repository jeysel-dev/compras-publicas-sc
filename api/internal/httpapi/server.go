package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeysel-dev/compras-publicas-sc/api/internal/httpapi/handlers"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/webpages"
)

const healthCheckTimeout = 3 * time.Second

// RedirectDef define os 12 redirects 308 permanentes (ADR-001).
type RedirectDef struct {
	OldPath string
	Target  string
}

var Redirects = []RedirectDef{
	{"/graficos/serie-temporal", "/serie-temporal"},
	{"/graficos/escalada-custo", "/aditivos"},
	{"/relatorios/variacao-custo-modalidade", "/aditivos#modalidade"},
	{"/relatorios/variacao-prazo-modalidade", "/aditivos"},
	{"/graficos/concentracao-fornecedor", "/fornecedores"},
	{"/relatorios/perfil-fornecedores", "/fornecedores#perfil"},
	{"/graficos/fornecedor-por-segmento", "/segmentos"},
	{"/relatorios/fornecedor-por-segmento", "/segmentos#contratos"},
	{"/graficos/diversidade-vencedores", "/orgaos"},
	{"/relatorios/perfil-orgaos", "/orgaos#perfil"},
	{"/relatorios/qualidade-dado-orgao", "/qualidade"},
	{"/metodologia", "/qualidade#metodologia"},
}

// NewRouter monta o roteador chi + Huma v2 + SSR html/template + /static + /health.
func NewRouter(pool *pgxpool.Pool, renderer *webpages.Renderer, cacheTTL time.Duration, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	// Health check usando o pool de produção real com timeout de 3s.
	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), healthCheckTimeout)
		defer cancel()

		w.Header().Set("Content-Type", "application/json")
		var one int
		if err := pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unhealthy"})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Assets estáticos com Cache-Control imutável apenas em /static/assets/* (spec 027).
	fileServer := http.StripPrefix("/static/", http.FileServer(http.FS(renderer.StaticFS())))
	r.Handle("/static/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/static/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, req)
	}))

	// Navegadores e a página /docs pedem /favicon.ico na raiz.
	r.Get("/favicon.ico", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/static/favicon.svg", http.StatusPermanentRedirect)
	})

	// 7 páginas consolidadas em html/template.
	for _, p := range webpages.Pages {
		r.Get(p.Path, renderer.Handler(p))
	}

	// 12 redirects 308 permanentes (ADR-001).
	for _, red := range Redirects {
		target := red.Target
		r.Get(red.OldPath, func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, target, http.StatusPermanentRedirect)
		})
	}

	// Huma v2 (OpenAPI 3.1 automático em /openapi.json e docs em /docs).
	humaCfg := huma.DefaultConfig("Compras Públicas SC — API (Go)", "0.2.0")
	humaCfg.Info.Description = "Serving layer em Go (chi + Huma v2 + pgx/v5 + sqlc) para as marts do pipeline dbt (spec 047)."
	humaAPI := humachi.New(r, humaCfg)

	apiHandlers := handlers.New(pool, cacheTTL, logger)
	apiHandlers.Register(humaAPI)

	return r
}
