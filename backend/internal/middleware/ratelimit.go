package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
)

const rateLimitLuaScript = `
local count = redis.call("INCR", KEYS[1])
if count == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
local pttl = redis.call("PTTL", KEYS[1])
if pttl < 0 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
	pttl = tonumber(ARGV[1])
end
return {count, pttl}
`

// RateLimit enforces a fixed-window Redis rate limit using an atomic Lua script.
// It fails open when the cache is unavailable or Redis returns an error.
func RateLimit(cache *database.Cache, scope string, limit int, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cache == nil || cache.Client == nil || limit <= 0 || window <= 0 {
			c.Next()
			return
		}

		if keyFn == nil {
			keyFn = KeyByIP
		}
		key := fmt.Sprintf("ratelimit:%s:%s", scope, keyFn(c))

		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		res, err := cache.Client.Eval(ctx, rateLimitLuaScript, []string{key}, window.Milliseconds()).Slice()
		if err != nil {
			slog.Warn("rate limiter redis error", "scope", scope, "error", err)
			c.Next()
			return
		}

		if len(res) < 2 {
			slog.Warn("rate limiter redis error", "scope", scope, "error", fmt.Errorf("unexpected lua result length: %d", len(res)))
			c.Next()
			return
		}

		count, okCount := toInt64(res[0])
		pttl, okTTL := toInt64(res[1])
		if !okCount || !okTTL {
			slog.Warn("rate limiter redis error", "scope", scope, "error", fmt.Errorf("unexpected lua result types: %T, %T", res[0], res[1]))
			c.Next()
			return
		}

		remaining := int64(limit) - count
		if remaining < 0 {
			remaining = 0
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Header("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))

		if count > int64(limit) {
			retryAfter := (pttl + 999) / 1000
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Header("Retry-After", strconv.FormatInt(retryAfter, 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded, please try again later",
			})
			return
		}

		c.Next()
	}
}

// KeyByIP returns the client IP address for IP-based rate limiting.
func KeyByIP(c *gin.Context) string {
	return c.ClientIP()
}

// KeyByUserOrIP returns a user-scoped key when authenticated, falling back to client IP.
func KeyByUserOrIP(c *gin.Context) string {
	if uid := GetAuthUserID(c); uid != uuid.Nil {
		return "user:" + uid.String()
	}
	return "ip:" + c.ClientIP()
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
