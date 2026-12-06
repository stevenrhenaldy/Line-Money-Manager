package middleware

import (
	"log/slog"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/metrics"
	"github.com/gin-gonic/gin"
)

// RequestLogger logs completed HTTP requests with structured fields via slog.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		duration := time.Since(start)
		status := c.Writer.Status()
		routePath := c.FullPath()
		if routePath == "" {
			routePath = "unmatched"
		}
		metrics.ObserveHTTPRequest(c.Request.Method, routePath, status, duration)

		latencyMs := float64(duration.Microseconds()) / 1000.0
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", latencyMs,
			"client_ip", c.ClientIP(),
			"user_agent", c.Request.UserAgent(),
		}

		switch {
		case status >= 500:
			slog.Error("http request", attrs...)
		case status >= 400:
			slog.Warn("http request", attrs...)
		default:
			slog.Info("http request", attrs...)
		}
	}
}
