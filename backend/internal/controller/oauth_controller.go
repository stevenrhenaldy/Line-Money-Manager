package controller

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

// OAuthController lets assistants connect by sign-in, following OAuth 2.1 as MCP asks.
type OAuthController struct {
	svc *service.OAuthService
}

func NewOAuthController(svc *service.OAuthService) *OAuthController {
	return &OAuthController{svc: svc}
}

// ResourceMetadata tells an assistant which server signs people in (RFC 9728).
func (ctrl *OAuthController) ResourceMetadata(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"resource":                 ctrl.svc.Resource(),
		"resource_name":            "Line Money Manager",
		"authorization_servers":    []string{ctrl.svc.Issuer()},
		"scopes_supported":         []string{service.OAuthScope},
		"bearer_methods_supported": []string{"header"},
	})
}

// ServerMetadata lists the sign-in addresses and what they support (RFC 8414).
func (ctrl *OAuthController) ServerMetadata(c *gin.Context) {
	issuer := ctrl.svc.Issuer()
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                         issuer,
		"authorization_endpoint":                         issuer + "/oauth/authorize",
		"token_endpoint":                                 issuer + "/oauth/token",
		"registration_endpoint":                          issuer + "/oauth/register",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"scopes_supported":                               []string{service.OAuthScope},
		"authorization_response_iss_parameter_supported": true,
	})
}

// Register is open to everyone, as the standard asks. It only accepts assistants we know.
func (ctrl *OAuthController) Register(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req dto.OAuthRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		oauthError(c, http.StatusBadRequest, "invalid_client_metadata", "expected a JSON object")
		return
	}
	client, err := ctrl.svc.Register(req)
	if errors.Is(err, service.ErrOAuthRedirectNotAllowed) {
		// Tells the owner what to add to MCP_REDIRECT_URIS for an assistant they trust.
		slog.Warn("assistant refused: redirect address not allowed", "redirect_uris", loggableURIs(req.RedirectURIs))
		oauthError(c, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
		return
	}
	if err != nil {
		logError(c, "oauth", "register client", err)
		oauthError(c, http.StatusInternalServerError, "server_error", "registration failed")
		return
	}
	c.JSON(http.StatusCreated, client)
}

// Authorize opens the page in the web app that asks the user. The app checks the request after
// they signed in, so nothing is decided here.
func (ctrl *OAuthController) Authorize(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, "/#/connect?"+c.Request.URL.Query().Encode())
}

func (ctrl *OAuthController) Preview(c *gin.Context) {
	var req dto.OAuthConnectRequest
	if !bindJSON(c, &req) {
		return
	}
	preview, err := ctrl.svc.Preview(req)
	if err != nil {
		connectError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (ctrl *OAuthController) Decide(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req dto.OAuthDecisionRequest
	if !bindJSON(c, &req) {
		return
	}
	var (
		target string
		err    error
	)
	if req.Allow {
		target, err = ctrl.svc.Allow(c.Request.Context(), middleware.GetAuthUserID(c), req.OAuthConnectRequest)
	} else {
		target, err = ctrl.svc.Deny(req.OAuthConnectRequest)
	}
	if err != nil {
		connectError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.OAuthDecisionResponse{RedirectURL: target})
}

// Token trades a code or a refresh token for new tokens.
func (ctrl *OAuthController) Token(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if err := c.Request.ParseForm(); err != nil {
		oauthError(c, http.StatusBadRequest, "invalid_request", "expected a form")
		return
	}
	// PostForm leaves out the address, where secrets would end up in logs.
	form := c.Request.PostForm
	var (
		tokens *dto.OAuthTokenResponse
		err    error
	)
	switch form.Get("grant_type") {
	case "authorization_code":
		tokens, err = ctrl.svc.Exchange(c.Request.Context(), form.Get("client_id"), form.Get("code"),
			form.Get("redirect_uri"), form.Get("code_verifier"), form.Get("resource"))
	case "refresh_token":
		tokens, err = ctrl.svc.Refresh(c.Request.Context(), form.Get("client_id"), form.Get("refresh_token"), form.Get("resource"))
	default:
		oauthError(c, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	switch {
	case errors.Is(err, service.ErrInvalidOAuthClient):
		oauthError(c, http.StatusUnauthorized, "invalid_client", err.Error())
	case errors.Is(err, service.ErrInvalidOAuthGrant):
		oauthError(c, http.StatusBadRequest, "invalid_grant", err.Error())
	case errors.Is(err, service.ErrInvalidOAuthTarget):
		oauthError(c, http.StatusBadRequest, "invalid_target", err.Error())
	case err != nil:
		logError(c, "oauth", "issue tokens", err)
		oauthError(c, http.StatusInternalServerError, "server_error", "could not issue tokens")
	default:
		c.JSON(http.StatusOK, tokens)
	}
}

// connectError answers the web app, where the user reads the message.
func connectError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrOAuthRedirectNotAllowed),
		errors.Is(err, service.ErrInvalidOAuthRequest):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrAPITokenLimitReached):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		logError(c, "oauth", "connect assistant", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not connect the assistant"})
	}
}

// oauthError answers an assistant in the form the standard sets.
func oauthError(c *gin.Context, status int, code, description string) {
	c.JSON(status, gin.H{"error": code, "error_description": description})
}

// loggableURIs keeps only the parts that say where an address leads, and few of them.
func loggableURIs(uris []string) []string {
	const maxLogged, maxLength = 3, 200
	logged := make([]string, 0, maxLogged)
	for _, uri := range uris[:min(len(uris), maxLogged)] {
		u, err := url.Parse(uri)
		if err != nil {
			continue
		}
		address := u.Scheme + "://" + u.Host + u.EscapedPath()
		logged = append(logged, address[:min(len(address), maxLength)])
	}
	return logged
}
