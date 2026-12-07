package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

const cspHeaderValue = "default-src 'self'; script-src 'self' https://static.line-scdn.net; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://profile.line-scdn.net https://obs.line-scdn.net https://*.line-scdn.net; connect-src 'self' https://api.line.me https://liffsdk.line-scdn.net; font-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'self' https://liff.line.me"

// SecurityHeaders attaches baseline HTTP security headers to every response.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		c.Header("Content-Security-Policy", cspHeaderValue)
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}
