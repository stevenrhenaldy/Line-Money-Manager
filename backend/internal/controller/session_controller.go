package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

const (
	sessionCookieName = "lmm_session"
	// sessionCookiePath keeps the cookie off every request except the sign-in ones.
	sessionCookiePath = "/api/v1/auth"
)

// ResumeSession signs a returning browser in with its session cookie, without going to LINE.
func (ctrl *AuthController) ResumeSession(c *gin.Context) {
	token, _ := c.Cookie(sessionCookieName) // a missing cookie is an empty token
	resp, err := ctrl.authService.ResumeSession(c.Request.Context(), token)
	if errors.Is(err, service.ErrNoSession) {
		if token != "" {
			ctrl.clearSessionCookie(c)
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		logError(c, "auth", "resume session", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "authentication failed"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Logout ends the browser's session. It needs no access token, which may have expired.
func (ctrl *AuthController) Logout(c *gin.Context) {
	token, _ := c.Cookie(sessionCookieName)
	if err := ctrl.authService.EndSession(c.Request.Context(), token); err != nil {
		// The browser still forgets the token, and the session expires by itself.
		logError(c, "auth", "end session", err)
	}
	ctrl.clearSessionCookie(c)
	c.Status(http.StatusNoContent)
}

// startSession is best effort: without a session the login still works until the tab closes.
func (ctrl *AuthController) startSession(c *gin.Context, userID uuid.UUID) {
	token, err := ctrl.authService.StartSession(c.Request.Context(), userID)
	if errors.Is(err, service.ErrNoSession) {
		return
	}
	if err != nil {
		logError(c, "auth", "start session", err)
		return
	}
	ctrl.setSessionCookie(c, token, int(service.SessionTTL/time.Second))
}

func (ctrl *AuthController) clearSessionCookie(c *gin.Context) {
	ctrl.setSessionCookie(c, "", -1)
}

// setSessionCookie hides the token from scripts (HttpOnly) and from requests that other sites
// start (SameSite=Strict).
func (ctrl *AuthController) setSessionCookie(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     sessionCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   ctrl.cfg.AppEnv == "production",
		SameSite: http.SameSiteStrictMode,
	})
}
