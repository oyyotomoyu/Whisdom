// Package webui embeds and serves the built React client. The root
// Makefile's build step copies client/dist here before the server is
// compiled, so the final server binary serves both the API and the web UI
// with no separate static folder to ship alongside it.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Handler serves the embedded frontend, falling back to index.html for any
// path that isn't a real file so client-side routing (React Router) still
// works on a hard refresh of a deep link such as /chat/conv_123.
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic("webui: embedded dist missing: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "."
		}
		if info, err := fs.Stat(sub, name); err != nil || info.IsDir() {
			clone := r.Clone(r.Context())
			clone.URL.Path = "/"
			fileServer.ServeHTTP(w, clone)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
