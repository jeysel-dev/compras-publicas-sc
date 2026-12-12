package webembed

import "embed"

// Templates contém o layout base e as 7 páginas analíticas em html/template.
//
//go:embed templates/*.html
var Templates embed.FS

// Static contém o build do frontend Vite (populado durante o build multi-stage
// ou via npm run build). O arquivo .gitkeep garante que //go:embed compile mesmo
// antes de rodar o build do frontend.
//
//go:embed all:static
var Static embed.FS
