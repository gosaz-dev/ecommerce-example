package storefront

import (
	_ "embed"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/gosaz/server"
)

//go:embed index.html
var indexHTML []byte

// RegisterRoutes mounts the embedded storefront SPA at / and self-hosted product SVGs.
func RegisterRoutes(router *server.Router) {
	router.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexHTML)
	})

	router.Get("/api/v1/storefront/images/{slug}.svg", func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSuffix(chi.URLParam(r, "slug"), ".svg")
		title := strings.ReplaceAll(strings.TrimSuffix(slug, "-alt"), "-", " ")
		c1, c2 := paletteForSlug(slug)
		svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 500" width="800" height="500">
  <defs>
    <linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%%" stop-color="%s"/>
      <stop offset="100%%" stop-color="%s"/>
    </linearGradient>
  </defs>
  <rect width="800" height="500" fill="url(#g)"/>
  <circle cx="640" cy="110" r="140" fill="rgba(255,255,255,0.08)"/>
  <circle cx="160" cy="410" r="170" fill="rgba(255,255,255,0.06)"/>
  <rect x="320" y="130" width="160" height="160" rx="28" fill="rgba(255,255,255,0.14)" stroke="rgba(255,255,255,0.35)" stroke-width="2"/>
  <text x="400" y="222" text-anchor="middle" fill="#ffffff" font-family="system-ui,sans-serif" font-size="44" font-weight="700">%s</text>
  <text x="400" y="346" text-anchor="middle" fill="rgba(255,255,255,0.92)" font-family="system-ui,sans-serif" font-size="24" font-weight="600">%s</text>
</svg>`, c1, c2, html.EscapeString(initials(title)), html.EscapeString(strings.ToUpper(title)))
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(svg))
	})
}

func paletteForSlug(slug string) (string, string) {
	palettes := [][2]string{
		{"#1e3a8a", "#3b82f6"},
		{"#064e3b", "#10b981"},
		{"#581c87", "#8b5cf6"},
		{"#7c2d12", "#ea580c"},
		{"#134e4a", "#14b8a6"},
		{"#312e81", "#6366f1"},
	}
	var sum int
	for _, r := range slug {
		sum += int(r)
	}
	p := palettes[sum%len(palettes)]
	return p[0], p[1]
}

func initials(title string) string {
	parts := strings.Fields(title)
	if len(parts) == 0 {
		return "GS"
	}
	if len(parts) == 1 {
		if len(parts[0]) >= 2 {
			return strings.ToUpper(parts[0][:2])
		}
		return strings.ToUpper(parts[0])
	}
	return strings.ToUpper(parts[0][:1] + parts[1][:1])
}
