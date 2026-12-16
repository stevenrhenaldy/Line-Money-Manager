package routes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestServeSPACaching(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("create folder for %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("index.html", "<html>one</html>")
	write("manifest.webmanifest", "{}")
	write("assets/index-abc123.js", "console.log(1)")

	r := gin.New()
	r.NoRoute(serveSPA(dir))
	get := func(path, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	cases := []struct {
		path      string
		wantCode  int
		wantCache string
	}{
		{"/", http.StatusOK, cacheRevalidate},
		{"/index.html", http.StatusOK, cacheRevalidate},
		{"/some/page", http.StatusOK, cacheRevalidate},
		{"/manifest.webmanifest", http.StatusOK, cacheRevalidate},
		{"/assets/index-abc123.js", http.StatusOK, cacheForever},
		{"/assets/index-old999.js", http.StatusNotFound, cacheNever},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			w := get(tc.path, "")
			if w.Code != tc.wantCode {
				t.Errorf("status = %d, want %d", w.Code, tc.wantCode)
			}
			if got := w.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tc.wantCache)
			}
		})
	}

	t.Run("index.html is only sent again after a new build", func(t *testing.T) {
		etag := get("/", "").Header().Get("ETag")
		if etag == "" {
			t.Fatal("index.html has no ETag")
		}
		if w := get("/", etag); w.Code != http.StatusNotModified {
			t.Fatalf("unchanged page: status = %d, want 304", w.Code)
		}
		write("index.html", "<html>two</html>")
		if w := get("/", etag); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "two") {
			t.Fatalf("new build: got %d %q, want the new page", w.Code, w.Body.String())
		}
	})
}
