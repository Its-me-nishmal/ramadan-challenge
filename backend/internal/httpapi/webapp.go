package httpapi

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// webApp serves the built SPA (web/dist). Real files are served as-is; unknown extension-less
// paths fall back to index.html so client-side routes work on reload. API-ish prefixes and
// missing files with an extension get a JSON/plain 404 instead of HTML.
func (s *Server) webApp(dir string) http.Handler {
	root := filepath.Clean(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if p == "/v1" || strings.HasPrefix(p, "/v1/") || p == "/mock" || strings.HasPrefix(p, "/mock/") {
			writeError(w, r, 404, "not_found", "not found")
			return
		}
		name := filepath.Join(root, filepath.FromSlash(p))
		if st, err := os.Stat(name); err != nil || st.IsDir() {
			if path.Ext(p) != "" {
				http.NotFound(w, r)
				return
			}
			name = filepath.Join(root, "index.html")
			p = "/index.html"
		}
		f, err := os.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		switch {
		case strings.HasPrefix(p, "/assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case p == "/index.html" || p == "/sw.js" || p == "/registerSW.js" || strings.HasSuffix(p, ".webmanifest") || strings.HasPrefix(p, "/workbox-"):
			h.Set("Cache-Control", "no-cache")
		default:
			h.Set("Cache-Control", "public, max-age=3600")
		}
		http.ServeContent(w, r, name, st.ModTime(), f)
	})
}
