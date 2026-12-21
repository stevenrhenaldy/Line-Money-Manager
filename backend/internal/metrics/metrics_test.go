package metrics

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestObserveHTTPRequestAndHistogram(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := NewRegistry()

	reg.ObserveHTTPRequest(http.MethodGet, "/api/v1/transactions", http.StatusOK, 3*time.Millisecond)
	reg.ObserveHTTPRequest(http.MethodGet, "/api/v1/transactions", http.StatusOK, 200*time.Millisecond)
	reg.ObserveHTTPRequest(http.MethodPost, "/api/v1/transactions", http.StatusCreated, 6*time.Second)
	reg.ObserveHTTPRequest(http.MethodGet, "/health", http.StatusOK, -5*time.Millisecond)

	r := gin.New()
	r.GET("/metrics", reg.Handler(nil, ""))

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}

	body := w.Body.String()

	expected := []string{
		"# HELP lmm_http_requests_total",
		"# TYPE lmm_http_requests_total counter",
		`lmm_http_requests_total{method="GET",route="/api/v1/transactions",status="200"} 2`,
		`lmm_http_requests_total{method="GET",route="/health",status="200"} 1`,
		`lmm_http_requests_total{method="POST",route="/api/v1/transactions",status="201"} 1`,
		"# HELP lmm_http_request_duration_seconds",
		"# TYPE lmm_http_request_duration_seconds histogram",
		`lmm_http_request_duration_seconds_bucket{le="0.005"} 2`,
		`lmm_http_request_duration_seconds_bucket{le="0.01"} 2`,
		`lmm_http_request_duration_seconds_bucket{le="0.1"} 2`,
		`lmm_http_request_duration_seconds_bucket{le="0.25"} 3`,
		`lmm_http_request_duration_seconds_bucket{le="5"} 3`,
		`lmm_http_request_duration_seconds_bucket{le="+Inf"} 4`,
		"lmm_http_request_duration_seconds_sum 6.203",
		"lmm_http_request_duration_seconds_count 4",
		"# TYPE go_goroutines gauge",
		"# TYPE go_memstats_alloc_bytes gauge",
	}

	for _, want := range expected {
		if !strings.Contains(body, want) {
			t.Errorf("expected body to contain %q\nbody:\n%s", want, body)
		}
	}
}

func TestRedisCacheMetricsAndHitRatio(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("omits ratio when no hits or misses", func(t *testing.T) {
		reg := NewRegistry()
		reg.IncRedisCache("error")

		r := gin.New()
		r.GET("/metrics", reg.Handler(nil, ""))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

		body := w.Body.String()
		if strings.Contains(body, "lmm_redis_cache_hit_ratio") {
			t.Fatalf("did not expect hit ratio when hits+misses==0:\n%s", body)
		}
		if !strings.Contains(body, `lmm_redis_cache_ops_total{result="error"} 1`) {
			t.Fatalf("expected error count 1:\n%s", body)
		}
	})

	t.Run("computes hit ratio accurately", func(t *testing.T) {
		reg := NewRegistry()
		reg.IncRedisCache("hit")
		reg.IncRedisCache("hit")
		reg.IncRedisCache("hit")
		reg.IncRedisCache("miss")
		reg.IncRedisCache("error")
		reg.IncRedisCache("error")

		r := gin.New()
		r.GET("/metrics", reg.Handler(nil, ""))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

		body := w.Body.String()
		wants := []string{
			"# TYPE lmm_redis_cache_ops_total counter",
			`lmm_redis_cache_ops_total{result="error"} 2`,
			`lmm_redis_cache_ops_total{result="hit"} 3`,
			`lmm_redis_cache_ops_total{result="miss"} 1`,
			"# TYPE lmm_redis_cache_hit_ratio gauge",
			"lmm_redis_cache_hit_ratio 0.75",
		}
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("expected %q in output:\n%s", want, body)
			}
		}
	})
}

func TestBotEventCounters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := NewRegistry()

	reg.IncBotEvent("message", "ok")
	reg.IncBotEvent("message", "ok")
	reg.IncBotEvent("postback", "error")

	r := gin.New()
	r.GET("/metrics", reg.Handler(nil, ""))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	body := w.Body.String()
	wants := []string{
		"# TYPE lmm_bot_events_total counter",
		`lmm_bot_events_total{event_type="message",status="ok"} 2`,
		`lmm_bot_events_total{event_type="postback",status="error"} 1`,
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in output:\n%s", want, body)
		}
	}
}

func TestHandlerBearerTokenAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := NewRegistry()

	r := gin.New()
	r.GET("/metrics", reg.Handler(nil, "super-secret-token"))

	cases := []struct {
		name       string
		authHeader string
		wantCode   int
	}{
		{name: "missing header", authHeader: "", wantCode: http.StatusUnauthorized},
		{name: "wrong scheme", authHeader: "Basic dXNlcjpwYXNz", wantCode: http.StatusUnauthorized},
		{name: "wrong token", authHeader: "Bearer wrong-token", wantCode: http.StatusUnauthorized},
		{name: "valid token", authHeader: "Bearer super-secret-token", wantCode: http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantCode {
				t.Fatalf("expected status %d, got %d (%s)", tc.wantCode, w.Code, w.Body.String())
			}
			if tc.wantCode == http.StatusUnauthorized && !strings.Contains(w.Body.String(), `"error":"unauthorized"`) {
				t.Fatalf("expected unauthorized JSON body, got %s", w.Body.String())
			}
		})
	}
}

func TestDeterministicAndConcurrentExposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := NewRegistry()

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				reg.ObserveHTTPRequest(http.MethodGet, "/a", http.StatusOK, 10*time.Millisecond)
				reg.ObserveHTTPRequest(http.MethodPost, "/b", http.StatusCreated, 20*time.Millisecond)
				reg.IncBotEvent("follow", "ok")
				reg.IncRedisCache("hit")
			}
		}()
	}
	wg.Wait()

	r := gin.New()
	r.GET("/metrics", reg.Handler(nil, ""))

	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if w1.Code != http.StatusOK || w2.Code != http.StatusOK {
		t.Fatalf("expected 200 responses, got %d and %d", w1.Code, w2.Code)
	}

	b1 := w1.Body.String()
	idxA := strings.Index(b1, `route="/a"`)
	idxB := strings.Index(b1, `route="/b"`)
	if idxA == -1 || idxB == -1 || idxA > idxB {
		t.Fatalf("expected deterministic sorted order for HTTP routes:\n%s", b1)
	}

	if !strings.Contains(b1, `lmm_http_requests_total{method="GET",route="/a",status="200"} 400`) {
		t.Fatalf("expected 400 GET /a requests:\n%s", b1)
	}
	if !strings.Contains(b1, `lmm_bot_events_total{event_type="follow",status="ok"} 400`) {
		t.Fatalf("expected 400 follow events:\n%s", b1)
	}
	if !strings.Contains(b1, `lmm_redis_cache_ops_total{result="hit"} 400`) {
		t.Fatalf("expected 400 redis hits:\n%s", b1)
	}
}

func TestPackageLevelHelpersAndLabelEscaping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	defaultRegistry = NewRegistry()
	t.Cleanup(func() {
		defaultRegistry = NewRegistry()
	})

	ObserveHTTPRequest(http.MethodGet, `/weird"route\path`, http.StatusNotFound, 5*time.Millisecond)
	IncBotEvent("message", "ok")
	IncRedisCache("miss")

	r := gin.New()
	r.GET("/metrics", Handler(nil, ""))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `route="/weird\"route\\path"`) {
		t.Fatalf("expected escaped label value in output:\n%s", body)
	}
	if !strings.Contains(body, `lmm_bot_events_total{event_type="message",status="ok"} 1`) {
		t.Fatalf("expected bot event metric:\n%s", body)
	}
	if !strings.Contains(body, `lmm_redis_cache_ops_total{result="miss"} 1`) {
		t.Fatalf("expected redis miss metric:\n%s", body)
	}
}

func TestPerRouteDurationHistogram(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := NewRegistry()

	reg.ObserveHTTPRequest(http.MethodGet, "/api/v1/budgets", http.StatusOK, 10*time.Millisecond)
	reg.ObserveHTTPRequest(http.MethodGet, "/api/v1/budgets", http.StatusOK, 30*time.Millisecond)
	reg.ObserveHTTPRequest(http.MethodPost, "/api/v1/budgets", http.StatusCreated, 200*time.Millisecond)

	r := gin.New()
	r.GET("/metrics", reg.Handler(nil, ""))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	wants := []string{
		"# HELP lmm_http_route_duration_seconds",
		"# TYPE lmm_http_route_duration_seconds histogram",
		`lmm_http_route_duration_seconds_bucket{le="0.01",method="GET",route="/api/v1/budgets"} 1`,
		`lmm_http_route_duration_seconds_bucket{le="0.05",method="GET",route="/api/v1/budgets"} 2`,
		`lmm_http_route_duration_seconds_bucket{le="+Inf",method="GET",route="/api/v1/budgets"} 2`,
		`lmm_http_route_duration_seconds_count{method="GET",route="/api/v1/budgets"} 2`,
		`lmm_http_route_duration_seconds_sum{method="GET",route="/api/v1/budgets"} 0.04`,
		`lmm_http_route_duration_seconds_bucket{le="0.25",method="POST",route="/api/v1/budgets"} 1`,
		`lmm_http_route_duration_seconds_count{method="POST",route="/api/v1/budgets"} 1`,
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("expected body to contain %q\nbody:\n%s", want, body)
		}
	}
}

func TestObserveHTTPRequestBoundsUnknownMethods(t *testing.T) {
	reg := NewRegistry()
	for i := 0; i < 1000; i++ {
		reg.ObserveHTTPRequest("X-RANDOM-"+strconv.Itoa(i), "/api/v1/x", http.StatusNotFound, time.Millisecond)
	}

	reg.mu.RLock()
	defer reg.mu.RUnlock()
	if len(reg.httpRequests) != 1 {
		t.Fatalf("httpRequests entries = %d, want 1", len(reg.httpRequests))
	}
	if len(reg.httpRouteDurations) != 1 {
		t.Fatalf("httpRouteDurations entries = %d, want 1", len(reg.httpRouteDurations))
	}
	for k, v := range reg.httpRequests {
		if k.method != "OTHER" || v != 1000 {
			t.Fatalf("httpRequests[%+v] = %d, want method OTHER with count 1000", k, v)
		}
	}
	for k, rh := range reg.httpRouteDurations {
		if k.method != "OTHER" || rh.count != 1000 {
			t.Fatalf("httpRouteDurations[%+v].count = %d, want method OTHER with count 1000", k, rh.count)
		}
	}
}

func TestNormalizeHTTPMethodKeepsStandardMethods(t *testing.T) {
	for _, m := range []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace,
	} {
		if got := normalizeHTTPMethod(m); got != m {
			t.Errorf("normalizeHTTPMethod(%q) = %q, want unchanged", m, got)
		}
	}
	if got := normalizeHTTPMethod("get"); got != "OTHER" {
		t.Errorf("normalizeHTTPMethod(%q) = %q, want OTHER (methods are case sensitive)", "get", got)
	}
}
