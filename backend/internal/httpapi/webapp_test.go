package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ramadanchallenge/internal/config"
)

func TestWebApp(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>spa</html>"), 0o644)
	os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("js"), 0o644)
	s := &Server{Deps: Deps{Cfg: &config.Config{}}}
	h := s.webApp(dir)
	cases := []struct {
		path string
		code int
		body string
	}{
		{"/", 200, "<html>spa</html>"},
		{"/c/demo", 200, "<html>spa</html>"},
		{"/assets/a.js", 200, "js"},
		{"/assets/missing.js", 404, ""},
		{"/v1/nope", 404, ""},
		{"/../../etc/passwd", 200, "<html>spa</html>"},
	}
	for _, c := range cases {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rr.Code != c.code {
			t.Errorf("%s: code %d want %d", c.path, rr.Code, c.code)
		}
		if c.body != "" && rr.Body.String() != c.body {
			t.Errorf("%s: body %q", c.path, rr.Body.String())
		}
	}
}
