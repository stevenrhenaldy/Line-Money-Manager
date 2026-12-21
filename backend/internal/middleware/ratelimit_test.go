package middleware

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestRateLimitNilCacheFailOpen(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name  string
		cache *database.Cache
	}{
		{name: "nil cache", cache: nil},
		{name: "nil redis client", cache: &database.Cache{Client: nil}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			nextCalled := false
			r.GET("/test", RateLimit(tc.cache, "test_scope", 5, time.Minute, KeyByIP), func(c *gin.Context) {
				nextCalled = true
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if !nextCalled {
				t.Fatalf("expected c.Next() to be called")
			}
			if w.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", w.Code)
			}
		})
	}
}

func TestRateLimitRedisErrorFailOpen(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   0,
	})
	defer client.Close()

	r := gin.New()
	nextCalled := false
	r.GET("/test", RateLimit(&database.Cache{Client: client}, "test_err", 5, time.Minute, KeyByIP), func(c *gin.Context) {
		nextCalled = true
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !nextCalled {
		t.Fatalf("expected c.Next() to be called on redis error")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 on fail-open, got %d", w.Code)
	}
}

func startFakeRedisEvalServer(t *testing.T, count *atomic.Int64, pttlMs int64) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				reader := bufio.NewReader(c)
				for {
					cmd, err := readRESPArray(reader)
					if err != nil {
						return
					}
					if len(cmd) == 0 {
						continue
					}
					switch strings.ToUpper(cmd[0]) {
					case "HELLO":
						_, _ = io.WriteString(c, "-ERR unknown command\r\n")
					case "EVAL":
						n := count.Add(1)
						_, _ = fmt.Fprintf(c, "*2\r\n:%d\r\n:%d\r\n", n, pttlMs)
					default:
						_, _ = io.WriteString(c, "+OK\r\n")
					}
				}
			}(conn)
		}
	}()

	return ln.Addr().String()
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return []string{line}, nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(line, "*"))
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimSuffix(lenLine, "\r\n")
		strLen, err := strconv.Atoi(strings.TrimPrefix(lenLine, "$"))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, strLen+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:strLen]))
	}
	return args, nil
}

func TestRateLimitAllowsAndBlocksRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var counter atomic.Int64
	addr := startFakeRedisEvalServer(t, &counter, 1500)

	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Protocol: 2,
	})
	defer client.Close()

	r := gin.New()
	r.GET("/limited", RateLimit(&database.Cache{Client: client}, "auth_liff", 2, time.Minute, KeyByIP), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// Request 1: count=1 <= 2 -> 200, remaining=1
	req := httptest.NewRequest(http.MethodGet, "/limited", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("req 1: expected 200, got %d", w.Code)
	}
	if w.Header().Get("X-RateLimit-Limit") != "2" || w.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("req 1: unexpected headers limit=%q remaining=%q", w.Header().Get("X-RateLimit-Limit"), w.Header().Get("X-RateLimit-Remaining"))
	}

	// Request 2: count=2 <= 2 -> 200, remaining=0
	req = httptest.NewRequest(http.MethodGet, "/limited", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("req 2: expected 200, got %d", w.Code)
	}
	if w.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("req 2: expected remaining=0, got %q", w.Header().Get("X-RateLimit-Remaining"))
	}

	// Request 3: count=3 > 2 -> 429, remaining=0, Retry-After=2
	req = httptest.NewRequest(http.MethodGet, "/limited", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("req 3: expected 429, got %d: %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-RateLimit-Limit") != "2" || w.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("req 3: unexpected headers limit=%q remaining=%q", w.Header().Get("X-RateLimit-Limit"), w.Header().Get("X-RateLimit-Remaining"))
	}
	if w.Header().Get("Retry-After") != "2" {
		t.Fatalf("req 3: expected Retry-After=2, got %q", w.Header().Get("Retry-After"))
	}
	if !strings.Contains(w.Body.String(), "rate limit exceeded, please try again later") {
		t.Fatalf("req 3: unexpected body %s", w.Body.String())
	}
}

func TestKeyByIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.RemoteAddr = "203.0.113.10:54321"

	if got := KeyByIP(c); got != "203.0.113.10" {
		t.Fatalf("expected 203.0.113.10, got %q", got)
	}
}

func TestKeyByUserOrIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("falls back to ip when unauthenticated", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Request.RemoteAddr = "198.51.100.7:1234"

		if got := KeyByUserOrIP(c); got != "ip:198.51.100.7" {
			t.Fatalf("expected ip:198.51.100.7, got %q", got)
		}
	})

	t.Run("uses user id when authenticated", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Request.RemoteAddr = "198.51.100.7:1234"
		c.Set(ContextUserIDKey, testutil.UUID(42))

		if got := KeyByUserOrIP(c); got != "user:"+testutil.UUID(42).String() {
			t.Fatalf("expected user:%s, got %q", testutil.UUID(42), got)
		}
	})
}
