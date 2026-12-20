package http

import (
	"embed"
	"net/http"
)

// brand holds the VimK icons, embedded so the binary serves them without
// files beside it.
//
//go:embed brand/favicon.ico brand/icon.svg
var brand embed.FS

// serveIcon serves one of the brand icons: public, like /healthz, and
// cacheable for a day, since browsers ask for it on every visit.
func serveIcon(name, contentType string) http.HandlerFunc {
	content, err := brand.ReadFile("brand/" + name)
	if err != nil {
		panic(err) // the go:embed directive guarantees the file
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(content)
	}
}
