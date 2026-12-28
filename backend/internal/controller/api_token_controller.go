package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

// APITokenController manages the access tokens for AI assistants in Settings.
type APITokenController struct {
	svc *service.APITokenService
}

func NewAPITokenController(svc *service.APITokenService) *APITokenController {
	return &APITokenController{svc: svc}
}

func (ctrl *APITokenController) List(c *gin.Context) {
	items, err := ctrl.svc.List(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		logError(c, "api_token", "list tokens", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load access tokens"})
		return
	}
	c.JSON(http.StatusOK, items)
}

func (ctrl *APITokenController) Create(c *gin.Context) {
	var req dto.CreateAPITokenRequest
	if !bindJSON(c, &req) {
		return
	}
	created, err := ctrl.svc.Create(c.Request.Context(), middleware.GetAuthUserID(c), req)
	switch {
	case errors.Is(err, service.ErrInvalidAPITokenName),
		errors.Is(err, service.ErrInvalidAPITokenLifetime),
		errors.Is(err, service.ErrAPITokenLimitReached):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		logError(c, "api_token", "create token", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create access token"})
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, created)
	}
}

func (ctrl *APITokenController) Revoke(c *gin.Context) {
	tokenID, ok := parseUUIDParam(c, "access token not found")
	if !ok {
		return
	}
	err := ctrl.svc.Revoke(c.Request.Context(), middleware.GetAuthUserID(c), tokenID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "access token not found"})
		return
	}
	if err != nil {
		logError(c, "api_token", "revoke token", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke access token"})
		return
	}
	c.Status(http.StatusNoContent)
}
