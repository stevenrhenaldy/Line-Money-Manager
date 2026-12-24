package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

// EmailController manages the signed-in user's own email address.
type EmailController struct {
	cfg      *config.Config
	emailSvc *service.EmailService
}

func NewEmailController(cfg *config.Config, emailSvc *service.EmailService) *EmailController {
	return &EmailController{cfg: cfg, emailSvc: emailSvc}
}

// RequestVerification sends a verification link and code to the address in the request.
func (ctrl *EmailController) RequestVerification(c *gin.Context) {
	var req dto.RequestEmailVerificationRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := ctrl.emailSvc.RequestVerification(c.Request.Context(), middleware.GetAuthUserID(c), req.Email); err != nil {
		handleEmailError(c, "send email verification", err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "sent"})
}

// ConfirmLink verifies an address from the link in the email. It is public: see VerifyLink. It must
// stay a POST behind a button, because mail scanners open every link they find.
func (ctrl *EmailController) ConfirmLink(c *gin.Context) {
	var req dto.ConfirmEmailLinkRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := ctrl.emailSvc.VerifyLink(c.Request.Context(), req.Token); err != nil {
		handleEmailError(c, "confirm email link", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "verified"})
}

// VerifyCode saves the address if the code is right.
func (ctrl *EmailController) VerifyCode(c *gin.Context) {
	var req dto.VerifyEmailCodeRequest
	if !bindJSON(c, &req) {
		return
	}
	user, err := ctrl.emailSvc.VerifyCode(c.Request.Context(), middleware.GetAuthUserID(c), req.Code)
	if err != nil {
		handleEmailError(c, "verify email code", err)
		return
	}
	c.JSON(http.StatusOK, dto.NewAuthUserResponse(user, ctrl.cfg.PhotosEnabled()))
}

// Remove forgets the user's address.
func (ctrl *EmailController) Remove(c *gin.Context) {
	user, err := ctrl.emailSvc.Remove(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		handleEmailError(c, "remove email", err)
		return
	}
	c.JSON(http.StatusOK, dto.NewAuthUserResponse(user, ctrl.cfg.PhotosEnabled()))
}

func handleEmailError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidEmailCode), errors.Is(err, service.ErrInvalidEmailLink):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
	case errors.Is(err, service.ErrEmailUnavailable):
		logError(c, "email", op, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": service.ErrEmailUnavailable.Error()})
	default:
		logError(c, "email", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
