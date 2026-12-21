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

type MerchantRuleController struct {
	svc *service.MerchantRuleService
}

func NewMerchantRuleController(svc *service.MerchantRuleService) *MerchantRuleController {
	return &MerchantRuleController{svc: svc}
}

func (ctrl *MerchantRuleController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	items, err := ctrl.svc.List(c.Request.Context(), userID)
	if err != nil {
		logError(c, "merchant_rule", "list rules", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load merchant rules"})
		return
	}
	c.JSON(http.StatusOK, items)
}

func (ctrl *MerchantRuleController) Upsert(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.UpsertMerchantRuleRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.Upsert(c.Request.Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidMerchantPattern),
			errors.Is(err, service.ErrInvalidCategoryType),
			errors.Is(err, service.ErrMerchantRuleLimitReached):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, service.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category_id"})
		default:
			logError(c, "merchant_rule", "upsert rule", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save merchant rule"})
		}
		return
	}

	c.JSON(http.StatusOK, item)
}

func (ctrl *MerchantRuleController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	ruleID, ok := parseIDParam(c)
	if !ok {
		return
	}

	if err := ctrl.svc.Delete(c.Request.Context(), userID, ruleID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "merchant rule not found"})
			return
		}
		logError(c, "merchant_rule", "delete rule", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete merchant rule"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}
