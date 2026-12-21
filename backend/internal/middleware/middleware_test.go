package middleware

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

type stubUserChecker struct {
	exists bool
	err    error
}

func (s stubUserChecker) UserExists(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.exists, s.err
}

func signTestToken(secret string, method jwt.SigningMethod, claims *JWTClaims) string {
	tok := jwt.NewWithClaims(method, claims)
	signed, _ := tok.SignedString([]byte(secret))
	return signed
}

func TestRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, GetRequestID(c))
	})

	t.Run("accepts safe X-Request-ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("X-Request-ID", "abc-123_XYZ.9")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Body.String() != "abc-123_XYZ.9" {
			t.Fatalf("body = %q, want abc-123_XYZ.9", w.Body.String())
		}
		if w.Header().Get("X-Request-ID") != "abc-123_XYZ.9" {
			t.Fatalf("header = %q", w.Header().Get("X-Request-ID"))
		}
	})

	t.Run("replaces unsafe or missing X-Request-ID with 32-char hex", func(t *testing.T) {
		for _, bad := range []string{"", "bad\nid", strings.Repeat("a", 65), "bad value!"} {
			req := httptest.NewRequest(http.MethodGet, "/ping", nil)
			if bad != "" {
				req.Header.Set("X-Request-ID", bad)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			got := w.Header().Get("X-Request-ID")
			if len(got) != 32 || got == bad {
				t.Fatalf("expected 32-char hex ID for %q, got %q", bad, got)
			}
		}
	})
}

func TestSecurityHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	// HTTP without X-Forwarded-Proto -> no HSTS
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
	if w.Header().Get("Permissions-Policy") == "" {
		t.Fatal("expected Permissions-Policy header")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self' https://liff.line.me") {
		t.Fatalf("unexpected CSP: %q", w.Header().Get("Content-Security-Policy"))
	}
	if w.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("did not expect HSTS on plain HTTP, got %q", w.Header().Get("Strict-Transport-Security"))
	}

	// X-Forwarded-Proto: https -> HSTS
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req)
	if w2.Header().Get("Strict-Transport-Security") != "max-age=31536000; includeSubDomains" {
		t.Fatalf("expected HSTS header, got %q", w2.Header().Get("Strict-Transport-Security"))
	}

	// TLS != nil -> HSTS
	reqTLS := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqTLS.TLS = &tls.ConnectionState{}
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, reqTLS)
	if w3.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("expected HSTS header when TLS is non-nil")
	}
}

func TestMaxBodyBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MaxBodyBytes(10))
	r.POST("/upload", func(c *gin.Context) {
		_, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.String(http.StatusRequestEntityTooLarge, "read-limit")
			return
		}
		c.Status(http.StatusOK)
	})

	// Within limit
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("12345")))
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wOK.Code)
	}

	// Exceeds Content-Length -> immediate 413 JSON
	wBig := httptest.NewRecorder()
	r.ServeHTTP(wBig, httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("12345678901")))
	if wBig.Code != http.StatusRequestEntityTooLarge || !strings.Contains(wBig.Body.String(), "request body too large") {
		t.Fatalf("expected 413 JSON, got %d %s", wBig.Code, wBig.Body.String())
	}
}

func TestJWTAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "super-secret-signing-key-32-bytes"

	validClaims := func() *JWTClaims {
		return &JWTClaims{
			UserID:     testutil.UUID(42),
			LineUserID: "U123",
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    JWTIssuer,
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}
	}

	t.Run("valid token passes", func(t *testing.T) {
		r := gin.New()
		r.Use(JWTAuth(secret))
		r.GET("/me", func(c *gin.Context) {
			if GetAuthUserID(c) != testutil.UUID(42) {
				t.Fatalf("uid = %d", GetAuthUserID(c))
			}
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+signTestToken(secret, jwt.SigningMethodHS256, validClaims()))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("rejects missing exp, zero uid, wrong alg, wrong issuer", func(t *testing.T) {
		r := gin.New()
		r.Use(JWTAuth(secret))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		noExp := validClaims()
		noExp.ExpiresAt = nil

		zeroUID := validClaims()
		zeroUID.UserID = testutil.UUID(0)

		wrongIss := validClaims()
		wrongIss.Issuer = "other-issuer"

		tokens := []string{
			signTestToken(secret, jwt.SigningMethodHS256, noExp),
			signTestToken(secret, jwt.SigningMethodHS256, zeroUID),
			signTestToken(secret, jwt.SigningMethodHS256, wrongIss),
			signTestToken(secret, jwt.SigningMethodHS512, validClaims()),
		}
		for _, tok := range tokens {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d", w.Code)
			}
		}
	})

	t.Run("checker rejects non-existent user and allows on error", func(t *testing.T) {
		tok := signTestToken(secret, jwt.SigningMethodHS256, validClaims())

		rMissing := gin.New()
		rMissing.Use(JWTAuth(secret, stubUserChecker{exists: false}))
		rMissing.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		rMissing.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 when user does not exist, got %d", w.Code)
		}

		rErr := gin.New()
		rErr.Use(JWTAuth(secret, stubUserChecker{exists: false, err: errors.New("db down")}))
		rErr.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })
		req2 := httptest.NewRequest(http.MethodGet, "/me", nil)
		req2.Header.Set("Authorization", "Bearer "+tok)
		w2 := httptest.NewRecorder()
		rErr.ServeHTTP(w2, req2)
		if w2.Code != http.StatusOK {
			t.Fatalf("expected 200 when checker errors, got %d", w2.Code)
		}
	})
}

func TestRequestLoggerSilencesHealthyProbes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	orig := slog.Default()
	t.Cleanup(func() { slog.SetDefault(orig) })

	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	healthStatus := http.StatusOK
	metricsStatus := http.StatusOK

	r := gin.New()
	r.Use(RequestID(), RequestLogger())
	r.GET("/health", func(c *gin.Context) { c.Status(healthStatus) })
	r.GET("/metrics", func(c *gin.Context) { c.Status(metricsStatus) })
	r.GET("/api/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, tc := range []struct {
		name       string
		path       string
		setStatus  func()
		wantEmpty  bool
		wantSubstr []string
	}{
		{
			name:      "healthy /health is silent",
			path:      "/health",
			setStatus: func() { healthStatus = http.StatusOK },
			wantEmpty: true,
		},
		{
			name:      "healthy /metrics is silent",
			path:      "/metrics",
			setStatus: func() { metricsStatus = http.StatusOK },
			wantEmpty: true,
		},
		{
			name:       "unhealthy /health logs ERROR",
			path:       "/health",
			setStatus:  func() { healthStatus = http.StatusServiceUnavailable },
			wantSubstr: []string{"level=ERROR", "path=/health", "status=503"},
		},
		{
			name:       "unauthorized /metrics logs WARN",
			path:       "/metrics",
			setStatus:  func() { metricsStatus = http.StatusUnauthorized },
			wantSubstr: []string{"level=WARN", "path=/metrics", "status=401"},
		},
		{
			name:       "normal route logs INFO",
			path:       "/api/ping",
			setStatus:  func() {},
			wantSubstr: []string{"level=INFO", "path=/api/ping", "status=200"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf.Reset()
			tc.setStatus()

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))

			out := buf.String()
			if tc.wantEmpty {
				if out != "" {
					t.Fatalf("expected no log output, got %q", out)
				}
				return
			}
			for _, sub := range tc.wantSubstr {
				if !strings.Contains(out, sub) {
					t.Fatalf("expected log output %q to contain %q", out, sub)
				}
			}
		})
	}
}

// Tokens issued before the UUID migration carry a numeric "uid". They must be rejected
// with 401 so the web app signs in again.
func TestJWTRejectsLegacyNumericUID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "super-secret-signing-key-32-bytes"

	r := gin.New()
	r.Use(JWTAuth(secret))
	r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

	legacy := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"uid":      42,
		"line_uid": "U123",
		"iss":      JWTIssuer,
		"exp":      time.Now().Add(time.Hour).Unix(),
	})
	signed, err := legacy.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign legacy token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("legacy numeric uid token: expected 401, got %d (%s)", w.Code, w.Body.String())
	}
}
