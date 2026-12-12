//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jeysel-dev/compras-publicas-sc/api/internal/config"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/db"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/webpages"
)

func setupTestServer(t *testing.T) http.Handler {
	t.Helper()
	cfg := config.Load()
	staticDir := cfg.StaticDir
	if staticDir == "" {
		staticDir = "../../webembed/static"
	}
	if _, err := os.Stat(staticDir); err != nil {
		t.Fatalf("static dir %s não encontrado: %v", staticDir, err)
	}

	renderer, err := webpages.New(staticDir)
	if err != nil {
		t.Fatalf("webpages.New: %v", err)
	}
	pool, err := db.NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatalf("db.NewPool: %v", err)
	}
	t.Cleanup(pool.Close)

	return NewRouter(pool, renderer, 0, nil)
}

func TestIntegrationHealthPagesRedirectsAndAPI(t *testing.T) {
	handler := setupTestServer(t)

	// 1. /health
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("/health = %d %s", rec.Code, rec.Body.String())
	}

	// 2. /openapi.json
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/openapi.json = %d", rec.Code)
	}
	var spec map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	paths, _ := spec["paths"].(map[string]any)
	for _, wantPath := range []string{
		"/api/v1/anos-disponiveis",
		"/api/v1/kpis-resumo",
		"/api/v1/contratos-temporal",
		"/api/v1/escalada-custo",
		"/api/v1/escalada-custo/resumo",
		"/api/v1/fornecedor-por-segmento",
		"/api/v1/fornecedor-por-segmento/contratos",
	} {
		if _, ok := paths[wantPath]; !ok {
			t.Errorf("openapi missing path %s", wantPath)
		}
	}

	// 3. 7 HTML pages
	for _, p := range webpages.Pages {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p.Path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("page %s status = %d, want 200", p.Path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `data-page="`+p.Page+`"`) {
			t.Errorf("page %s missing data-page=%q", p.Path, p.Page)
		}
		if !strings.Contains(body, `/static/assets/`) {
			t.Errorf("page %s missing hashed Vite asset", p.Path)
		}
	}

	// 4. 12 redirects 308
	for _, red := range Redirects {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, red.OldPath, nil))
		if rec.Code != http.StatusPermanentRedirect {
			t.Errorf("redirect %s status = %d, want 308", red.OldPath, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != red.Target {
			t.Errorf("redirect %s Location = %q, want %q", red.OldPath, got, red.Target)
		}
	}

	// 5. All 15 API domains (+ sub-endpoints)
	endpoints := []string{
		"/api/v1/anos-disponiveis",
		"/api/v1/kpis-resumo",
		"/api/v1/modalidades",
		"/api/v1/ramos",
		"/api/v1/orgaos",
		"/api/v1/orgaos?ano_inicio=2020&ano_fim=2025",
		"/api/v1/perfil-fornecedores",
		"/api/v1/qualidade-dado-orgao",
		"/api/v1/top-aditivos?top_n=5",
		"/api/v1/variacao-prazo-modalidade",
		"/api/v1/variacao-custo-modalidade?tipo_variacao=acrescimo",
		"/api/v1/concentracao-fornecedor?top_n=5",
		"/api/v1/contratos-temporal?tp_recorte=Geral",
		"/api/v1/diversidade-vencedores?limit=10",
		"/api/v1/diversidade-vencedores/resumo",
		"/api/v1/escalada-custo?limit=10",
		"/api/v1/escalada-custo/resumo?tipo_variacao=acrescimo",
		"/api/v1/fornecedor-por-segmento?top_n=5",
		"/api/v1/fornecedor-por-segmento/contratos?limit=10",
	}
	for _, ep := range endpoints {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d: %s", ep, rec.Code, rec.Body.String())
			continue
		}
		var parsed any
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Errorf("GET %s invalid JSON: %v", ep, err)
		}
	}

	// 6. 422 validation on invalid enum (spec 045 & escalada-custo)
	for _, bad := range []string{
		"/api/v1/contratos-temporal?tp_recorte=Invalido",
		"/api/v1/escalada-custo/resumo?tipo_variacao=invalido",
		"/api/v1/variacao-custo-modalidade?tipo_variacao=invalido",
	} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("GET %s = %d, want 422", bad, rec.Code)
		}
	}
}
