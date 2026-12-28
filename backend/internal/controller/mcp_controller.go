package controller

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/mcpserver"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

// MCPController lets AI assistants read a user's data. It accepts only the access tokens made
// for this, never the web app's own sign-in.
type MCPController struct {
	tokens         *service.APITokenService
	server         *mcpserver.Server
	allowedOrigins []string
	// challenge tells an assistant without a valid token how to sign in.
	challenge string
}

// NewMCPController takes oauth as nil when assistants may not connect by sign-in.
func NewMCPController(
	tokens *service.APITokenService, oauth *service.OAuthService, server *mcpserver.Server, allowedOrigins []string,
) *MCPController {
	challenge := "Bearer"
	if oauth != nil {
		challenge = fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource/mcp", scope="%s"`,
			oauth.Issuer(), service.OAuthScope)
	}
	return &MCPController{tokens: tokens, server: server, allowedOrigins: allowedOrigins, challenge: challenge}
}

// CheckOrigin refuses requests that another website makes in someone's browser. The router's
// CORS check trusts any address that matches the Host header, which such a site can arrange
// (DNS rebinding). Assistants are not web pages and send no Origin.
func (ctrl *MCPController) CheckOrigin(c *gin.Context) {
	if origin := c.GetHeader("Origin"); origin != "" && !slices.Contains(ctrl.allowedOrigins, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden origin"})
		return
	}
	c.Next()
}

// Authenticate signs the request in with its access token.
func (ctrl *MCPController) Authenticate(c *gin.Context) {
	scheme, token, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		token = ""
	}
	userID, err := ctrl.tokens.Authenticate(c.Request.Context(), strings.TrimSpace(token))
	if errors.Is(err, service.ErrInvalidAPIToken) {
		c.Header("WWW-Authenticate", ctrl.challenge)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		logError(c, "mcp", "authenticate", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "authentication failed"})
		return
	}
	c.Set(middleware.ContextUserIDKey, userID)
	c.Next()
}

func (ctrl *MCPController) Handle(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctrl.server.ServeUser(middleware.GetAuthUserID(c), c.Writer, c.Request)
}
