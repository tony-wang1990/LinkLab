package api

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:webdist
var embeddedWebFS embed.FS

func spaHandler() http.Handler {
	sub, err := fs.Sub(embeddedWebFS, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileSrv := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "not_found", "API route not found")
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		trimmed := strings.TrimPrefix(clean, "/")
		if trimmed != "" {
			if f, err := sub.Open(trimmed); err == nil {
				st, sErr := f.Stat()
				_ = f.Close()
				if sErr == nil && !st.IsDir() {
					fileSrv.ServeHTTP(w, r)
					return
				}
			}
		}
		// Fallback to index.html for client-side SPA routes
		idx, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("LinkLab API is running. Build web UI (`make build-web`) to serve the console.\n"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(idx)
	})
}
