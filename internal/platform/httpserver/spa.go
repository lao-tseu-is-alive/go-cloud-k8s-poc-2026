package httpserver

import (
	"io/fs"
	"net/http"
)

// SPA serves the static assets of a built single-page application and falls
// back to index.html for any path that does not match a file, enabling
// client-side routing in the Vuetify SPA.
func SPA(frontendFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(frontendFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fileServer.ServeHTTP(w, r)
			return
		}
		// Serve the file when it exists in the embedded FS; otherwise fall back
		// to index.html so the SPA router can handle the route client-side.
		if _, err := fs.Stat(frontendFS, r.URL.Path[1:]); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})
}
