package webpages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"

	"github.com/jeysel-dev/compras-publicas-sc/api/webembed"
)

// PageDef define o mapeamento rota -> template -> atributo data-page (ADR-001).
type PageDef struct {
	Path         string
	TemplateName string
	Page         string
}

// Pages lista as 7 páginas consolidadas por domínio analítico.
var Pages = []PageDef{
	{Path: "/", TemplateName: "home.html", Page: "home"},
	{Path: "/serie-temporal", TemplateName: "grafico_serie_temporal.html", Page: "serie-temporal"},
	{Path: "/aditivos", TemplateName: "pagina_aditivos.html", Page: "aditivos"},
	{Path: "/fornecedores", TemplateName: "pagina_fornecedores.html", Page: "fornecedores"},
	{Path: "/segmentos", TemplateName: "pagina_segmentos.html", Page: "segmentos"},
	{Path: "/orgaos", TemplateName: "pagina_orgaos.html", Page: "orgaos"},
	{Path: "/qualidade", TemplateName: "pagina_qualidade.html", Page: "qualidade"},
}

type manifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

type pageData struct {
	Page    string
	MainJS  string
	MainCSS []string
}

// Renderer pré-compila os templates HTML e resolve o manifest do Vite (spec 027).
type Renderer struct {
	templates map[string]*template.Template
	mainJS    string
	mainCSS   []string
	staticFS  fs.FS
}

// New carrega o manifest do Vite (fail-fast se ausente, spec 027) e pré-compila
// os 7 templates html/template. Se staticDirOverride for informado, lê assets
// desse diretório em disco; caso contrário usa webembed.Static embutido no binário.
func New(staticDirOverride string) (*Renderer, error) {
	var staticFS fs.FS
	if staticDirOverride != "" {
		staticFS = os.DirFS(staticDirOverride)
	} else {
		sub, err := fs.Sub(webembed.Static, "static")
		if err != nil {
			return nil, fmt.Errorf("erro ao abrir embed static: %w", err)
		}
		staticFS = sub
	}

	manifestBytes, err := fs.ReadFile(staticFS, ".vite/manifest.json")
	if err != nil {
		return nil, fmt.Errorf(
			"manifest do Vite não encontrado em .vite/manifest.json — rode `npm run build` em web/ antes de iniciar a API (spec 027): %w",
			err,
		)
	}

	var manifest map[string]manifestEntry
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return nil, fmt.Errorf("erro ao decodificar manifest do Vite: %w", err)
	}
	entry, ok := manifest["src/main.ts"]
	if !ok || entry.File == "" {
		return nil, fmt.Errorf("manifest do Vite não tem entrada válida para src/main.ts (spec 027)")
	}

	mainCSS := make([]string, 0, len(entry.CSS))
	for _, css := range entry.CSS {
		mainCSS = append(mainCSS, "/static/"+css)
	}

	tmpls := make(map[string]*template.Template, len(Pages))
	for _, p := range Pages {
		t, err := template.ParseFS(webembed.Templates, "templates/layout.html", "templates/"+p.TemplateName)
		if err != nil {
			return nil, fmt.Errorf("erro ao compilar template %s: %w", p.TemplateName, err)
		}
		tmpls[p.TemplateName] = t
	}

	return &Renderer{
		templates: tmpls,
		mainJS:    "/static/" + entry.File,
		mainCSS:   mainCSS,
		staticFS:  staticFS,
	}, nil
}

// StaticFS retorna o fs.FS dos assets estáticos do frontend.
func (r *Renderer) StaticFS() fs.FS {
	return r.staticFS
}

// Handler retorna um http.HandlerFunc para renderizar uma página analítica.
func (r *Renderer) Handler(p PageDef) http.HandlerFunc {
	tmpl := r.templates[p.TemplateName]
	data := pageData{
		Page:    p.Page,
		MainJS:  r.mainJS,
		MainCSS: r.mainCSS,
	}
	return func(w http.ResponseWriter, req *http.Request) {
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			http.Error(w, "erro interno ao renderizar página", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	}
}
