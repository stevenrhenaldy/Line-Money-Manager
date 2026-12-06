package routes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/controller"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func makeTestToken(t *testing.T, secret string, userID uint64) string {
	t.Helper()
	now := time.Now()
	claims := middleware.JWTClaims{
		UserID:     userID,
		LineUserID: "U123456",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func TestRouterEndpointsAndSecurity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>SPA</html>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte("console.log('ok')"), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	cfg := &config.Config{
		AppEnv:             "test",
		StaticDir:          staticDir,
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		JWTSecret:          "test-secret-key",
		LineLiffID:         "123456-liff",
		LineChannelSecret:  "channel-secret",
	}

	r := NewRouter(
		cfg,
		nil,
		nil,
		controller.NewAuthController(cfg, nil, nil, nil),
		controller.NewTransactionController(nil),
		controller.NewCategoryController(nil),
		controller.NewExportController(nil),
		controller.NewWebhookController(cfg, nil),
		nil,
	)

	t.Run("GET /api/v1/config returns liff_id and security headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "123456-liff") {
			t.Fatalf("expected liff_id in body, got %s", w.Body.String())
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("missing X-Content-Type-Options header")
		}
		if w.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Fatalf("missing X-Frame-Options header")
		}
		if w.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
			t.Fatalf("missing Referrer-Policy header")
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
			t.Fatalf("missing CORS header, got %q", w.Header().Get("Access-Control-Allow-Origin"))
		}
	})

	t.Run("GET /health returns 503 when postgres is nil/down", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), `"meilisearch":"disabled"`) {
			t.Fatalf("expected meilisearch disabled in /health, got %s", w.Body.String())
		}
	})

	t.Run("GET /metrics returns Prometheus metrics and enforces MetricsToken when set", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for /metrics without token, got %d: %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "lmm_http_requests_total") {
			t.Fatalf("expected lmm_http_requests_total in /metrics body")
		}

		protectedCfg := &config.Config{
			AppEnv:             "test",
			StaticDir:          staticDir,
			CORSAllowedOrigins: []string{"http://localhost:5173"},
			JWTSecret:          "test-secret-key",
			MetricsToken:       "secret-metrics-token",
		}
		protectedRouter := NewRouter(
			protectedCfg,
			nil,
			nil,
			controller.NewAuthController(protectedCfg, nil, nil, nil),
			controller.NewTransactionController(nil),
			controller.NewCategoryController(nil),
			controller.NewExportController(nil),
			controller.NewWebhookController(protectedCfg, nil),
			nil,
		)

		unauthReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		unauthW := httptest.NewRecorder()
		protectedRouter.ServeHTTP(unauthW, unauthReq)
		if unauthW.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for /metrics without bearer token, got %d", unauthW.Code)
		}

		authReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		authReq.Header.Set("Authorization", "Bearer secret-metrics-token")
		authW := httptest.NewRecorder()
		protectedRouter.ServeHTTP(authW, authReq)
		if authW.Code != http.StatusOK {
			t.Fatalf("expected 200 for /metrics with valid bearer token, got %d", authW.Code)
		}
	})

	t.Run("Protected route rejects unauthenticated request", func(t *testing.T) {
		for _, p := range []string{"/api/v1/transactions", "/api/v1/transactions/analytics", "/api/v1/transactions/trends"} {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("%s expected 401, got %d", p, w.Code)
			}
		}
	})

	t.Run("Analytics route is matched before :id route", func(t *testing.T) {
		tok := makeTestToken(t, cfg.JWTSecret, 1)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/analytics?year=1999", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid year") {
			t.Fatalf("expected 400 invalid year from Analytics handler, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Trends route is matched before :id route", func(t *testing.T) {
		tok := makeTestToken(t, cfg.JWTSecret, 1)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/trends?months=13", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid months") {
			t.Fatalf("expected 400 invalid months from Trends handler, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Validation errors return 400", func(t *testing.T) {
		tok := makeTestToken(t, cfg.JWTSecret, 1)

		cases := []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/v1/transactions?year=1999"},
			{http.MethodGet, "/api/v1/transactions?month=13"},
			{http.MethodGet, "/api/v1/transactions/analytics?year=1999"},
			{http.MethodGet, "/api/v1/transactions/analytics?year=2101"},
			{http.MethodGet, "/api/v1/transactions/analytics?year=abc"},
			{http.MethodGet, "/api/v1/transactions/analytics?month=0"},
			{http.MethodGet, "/api/v1/transactions/analytics?month=13"},
			{http.MethodGet, "/api/v1/transactions/analytics?month=abc"},
			{http.MethodGet, "/api/v1/transactions/trends?months=0"},
			{http.MethodGet, "/api/v1/transactions/trends?months=13"},
			{http.MethodGet, "/api/v1/transactions/trends?months=abc"},
			{http.MethodGet, "/api/v1/transactions/search"},
			{http.MethodGet, "/api/v1/transactions/search?q=coffee&type=3"},
			{http.MethodGet, "/api/v1/transactions/search?q=coffee&category_id=0"},
			{http.MethodGet, "/api/v1/transactions/search?q=coffee&limit=101"},
			{http.MethodGet, "/api/v1/transactions/abc"},
			{http.MethodDelete, "/api/v1/transactions/0"},
			{http.MethodGet, "/api/v1/categories?type=3"},
			{http.MethodDelete, "/api/v1/categories/0"},
			{http.MethodGet, "/api/v1/export/download?format=xml"},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%s %s expected 400, got %d: %s", tc.method, tc.path, w.Code, w.Body.String())
			}
		}

		jsonCases := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodPut, "/api/v1/auth/me", `{}`},
			{http.MethodPut, "/api/v1/auth/me", `{"language_id":1,"currency_id":1,"timezone":"Invalid/Zone"}`},
			{http.MethodPost, "/api/v1/categories", `{}`},
		}
		for _, tc := range jsonCases {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%s %s expected 400, got %d: %s", tc.method, tc.path, w.Code, w.Body.String())
			}
		}
	})

	t.Run("Webhook rejects invalid signature with 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(`{"events":[]}`))
		req.Header.Set("X-Line-Signature", "invalid-sig")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("API and webhook unknown routes return 404 JSON", func(t *testing.T) {
		for _, p := range []string{"/api/v1/unknown", "/api/foo", "/webhook/extra"} {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusNotFound {
				t.Fatalf("%s expected 404, got %d", p, w.Code)
			}
			if !strings.Contains(w.Body.String(), `"not found"`) {
				t.Fatalf("%s expected JSON not found, got %s", p, w.Body.String())
			}
		}
	})

	t.Run("SPA static serving and path traversal protection", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "console.log('ok')") {
			t.Fatalf("expected app.js content, got %d: %s", w.Code, w.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/dashboard/settings", nil)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<html>SPA</html>") {
			t.Fatalf("expected SPA index.html fallback, got %d: %s", w.Code, w.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/../../etc/passwd", nil)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if strings.Contains(w.Body.String(), "root:") {
			t.Fatalf("path traversal leaked /etc/passwd")
		}
	})

	t.Run("Rate-limited routes fail open when cache is nil", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/liff", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("POST /api/v1/auth/liff expected 400, got %d: %s", w.Code, w.Body.String())
		}

		tok := makeTestToken(t, cfg.JWTSecret, 1)
		req = httptest.NewRequest(http.MethodPost, "/api/v1/export", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("POST /api/v1/export expected 400, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("TrustedProxies controls X-Forwarded-For trust", func(t *testing.T) {
		var observedIP string
		r.GET("/test-client-ip", func(c *gin.Context) {
			observedIP = c.ClientIP()
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test-client-ip", nil)
		req.RemoteAddr = "10.0.0.5:1234"
		req.Header.Set("X-Forwarded-For", "203.0.113.99")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if observedIP != "10.0.0.5" {
			t.Fatalf("expected untrusted proxy to yield 10.0.0.5, got %q", observedIP)
		}

		trustedCfg := &config.Config{
			AppEnv:             "test",
			StaticDir:          staticDir,
			CORSAllowedOrigins: []string{"http://localhost:5173"},
			TrustedProxies:     []string{"10.0.0.0/8"},
			JWTSecret:          "test-secret-key",
			LineLiffID:         "123456-liff",
			LineChannelSecret:  "channel-secret",
		}
		trustedRouter := NewRouter(
			trustedCfg,
			nil,
			nil,
			controller.NewAuthController(trustedCfg, nil, nil, nil),
			controller.NewTransactionController(nil),
			controller.NewCategoryController(nil),
			controller.NewExportController(nil),
			controller.NewWebhookController(trustedCfg, nil),
			nil,
		)
		trustedRouter.GET("/test-client-ip", func(c *gin.Context) {
			observedIP = c.ClientIP()
			c.Status(http.StatusOK)
		})
		w = httptest.NewRecorder()
		trustedRouter.ServeHTTP(w, req)
		if observedIP != "203.0.113.99" {
			t.Fatalf("expected trusted proxy to yield 203.0.113.99, got %q", observedIP)
		}
	})
}
