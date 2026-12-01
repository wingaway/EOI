// Package web serves the model-driven EOI workbench.
//
// The frontend is shipped with the Go binary. It is not a static mock: every
// screen is assembled from the active compiled model and the tenant's own API
// data. The browser never holds execution authority; it composes requests and
// the server revalidates every governed action.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed index.html favicon.svg css js
var assets embed.FS

// Handler serves the workbench at /workspace/.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		path := r.URL.Path
		if strings.HasPrefix(path, "/workspace") {
			path = strings.TrimPrefix(path, "/workspace")
		}
		if path == "" {
			path = "/"
		}
		if path == "/" || strings.HasSuffix(path, "/") || strings.HasSuffix(path, ".html") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		next := r.Clone(r.Context())
		next.URL.Path = path
		files.ServeHTTP(w, next)
	})
}
