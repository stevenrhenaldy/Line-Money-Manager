package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var curatedTimezones = []string{
	"Asia/Taipei",
	"Asia/Jakarta",
	"Asia/Tokyo",
	"Asia/Singapore",
	"Asia/Kuala_Lumpur",
	"Asia/Bangkok",
	"Asia/Seoul",
	"Asia/Hong_Kong",
	"Asia/Shanghai",
	"UTC",
	"America/New_York",
	"America/Los_Angeles",
	"Europe/London",
	"Europe/Berlin",
	"Australia/Sydney",
}

type AuthController struct {
	cfg         *config.Config
	authService *service.AuthService
	userRepo    *repository.UserRepository
	refRepo     *repository.ReferenceRepository
}

func NewAuthController(
	cfg *config.Config,
	authService *service.AuthService,
	userRepo *repository.UserRepository,
	refRepo *repository.ReferenceRepository,
) *AuthController {
	return &AuthController{
		cfg:         cfg,
		authService: authService,
		userRepo:    userRepo,
		refRepo:     refRepo,
	}
}

func (ctrl *AuthController) GetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"liff_id": ctrl.cfg.LineLiffID})
}

func (ctrl *AuthController) LiffLogin(c *gin.Context) {
	var req dto.LiffAuthRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := ctrl.authService.AuthenticateLiff(c.Request.Context(), req.IDToken)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidLiffToken):
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		case errors.Is(err, service.ErrUserNotEnrolled):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		default:
			logError(c, "auth", "liff login", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "authentication failed"})
		}
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *AuthController) Me(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	user, err := ctrl.userRepo.FindByID(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		logError(c, "auth", "load user", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user profile"})
		return
	}

	c.JSON(http.StatusOK, toAuthUserResponse(user))
}

func (ctrl *AuthController) SettingsOptions(c *gin.Context) {
	ctx := c.Request.Context()
	languages, err := ctrl.refRepo.ListLanguages(ctx)
	if err != nil {
		logError(c, "auth", "list languages", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load languages"})
		return
	}

	currencies, err := ctrl.refRepo.ListCurrencies(ctx)
	if err != nil {
		logError(c, "auth", "list currencies", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load currencies"})
		return
	}

	tzCopy := make([]string, len(curatedTimezones))
	copy(tzCopy, curatedTimezones)

	c.JSON(http.StatusOK, dto.SettingsOptionsResponse{
		Languages:  languages,
		Currencies: currencies,
		Timezones:  tzCopy,
	})
}

func (ctrl *AuthController) UpdatePreferences(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req dto.UpdatePreferencesRequest
	if !bindJSON(c, &req) {
		return
	}

	if _, err := time.LoadLocation(req.Timezone); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timezone"})
		return
	}

	ctx := c.Request.Context()
	if _, err := ctrl.refRepo.FindLanguageByID(ctx, req.LanguageID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid language_id"})
			return
		}
		logError(c, "auth", "find language", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to validate language"})
		return
	}

	if _, err := ctrl.refRepo.FindCurrencyByID(ctx, req.CurrencyID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid currency_id"})
			return
		}
		logError(c, "auth", "find currency", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to validate currency"})
		return
	}

	user, err := ctrl.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		logError(c, "auth", "load user", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user profile"})
		return
	}

	if err := ctrl.userRepo.UpdateFields(ctx, user.LineUserID, map[string]any{
		"language_id": req.LanguageID,
		"currency_id": req.CurrencyID,
		"timezone":    req.Timezone,
	}); err != nil {
		logError(c, "auth", "update preferences", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update preferences"})
		return
	}

	updated, err := ctrl.userRepo.FindByID(ctx, userID)
	if err != nil {
		logError(c, "auth", "reload user", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load updated user profile"})
		return
	}

	c.JSON(http.StatusOK, toAuthUserResponse(updated))
}

func (ctrl *AuthController) UpdateCarrierCode(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req dto.UpdateCarrierCodeRequest
	if !bindJSON(c, &req) {
		return
	}

	normalized, err := textutil.NormalizeCarrierCode(req.CarrierCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	user, err := ctrl.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		logError(c, "auth", "load user", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user profile"})
		return
	}

	if err := ctrl.userRepo.UpdateFields(ctx, user.LineUserID, map[string]any{
		"carrier_code": normalized,
	}); err != nil {
		logError(c, "auth", "update carrier code", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update carrier code"})
		return
	}

	updated, err := ctrl.userRepo.FindByID(ctx, userID)
	if err != nil {
		logError(c, "auth", "reload user", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load updated user profile"})
		return
	}

	c.JSON(http.StatusOK, toAuthUserResponse(updated))
}

func (ctrl *AuthController) DeleteAccount(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if err := ctrl.authService.DeleteAccount(c.Request.Context(), userID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		logError(c, "auth", "delete account", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete account"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func toAuthUserResponse(user *model.User) dto.AuthUserResponse {
	return dto.AuthUserResponse{
		ID:               user.ID,
		LineUserID:       user.LineUserID,
		DisplayName:      user.DisplayName,
		PictureURL:       user.PictureURL,
		CurrencyCode:     user.CurrencyCode(),
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
		LanguageCode:     user.LanguageCode(),
		Timezone:         user.Timezone,
		CarrierCode:      user.CarrierCode,
	}
}
