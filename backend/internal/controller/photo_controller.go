package controller

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/photostore"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

type PhotoController struct {
	svc *service.PhotoService
}

func NewPhotoController(svc *service.PhotoService) *PhotoController {
	return &PhotoController{svc: svc}
}

// Add keeps an uploaded photo with a transaction.
func (ctrl *PhotoController) Add(c *gin.Context) {
	transactionID, ok := parseIDParam(c)
	if !ok {
		return
	}
	image, ok := readImageUpload(c)
	if !ok {
		return
	}
	item, err := ctrl.svc.Add(c.Request.Context(), middleware.GetAuthUserID(c), transactionID, image)
	if err != nil {
		handlePhotoError(c, "add photo", err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

// List returns the photos of a transaction, without the images.
func (ctrl *PhotoController) List(c *gin.Context) {
	transactionID, ok := parseIDParam(c)
	if !ok {
		return
	}
	resp, err := ctrl.svc.List(c.Request.Context(), middleware.GetAuthUserID(c), transactionID)
	if err != nil {
		handlePhotoError(c, "list photos", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Image sends the photo itself.
func (ctrl *PhotoController) Image(c *gin.Context) {
	photoID, ok := parseUUIDParam(c, "photo not found")
	if !ok {
		return
	}
	data, err := ctrl.svc.Image(c.Request.Context(), middleware.GetAuthUserID(c), photoID)
	if err != nil {
		handlePhotoError(c, "read photo", err)
		return
	}
	// A private photo must never stay in a shared cache, such as Cloudflare's.
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func (ctrl *PhotoController) Delete(c *gin.Context) {
	photoID, ok := parseUUIDParam(c, "photo not found")
	if !ok {
		return
	}
	if err := ctrl.svc.Delete(c.Request.Context(), middleware.GetAuthUserID(c), photoID); err != nil {
		handlePhotoError(c, "delete photo", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func handlePhotoError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "photo not found"})
	case errors.Is(err, imagetool.ErrTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, imagetool.ErrUnsupported),
		errors.Is(err, repository.ErrTransactionPhotosFull),
		errors.Is(err, repository.ErrUserPhotosFull):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, photostore.ErrDiskFull):
		logError(c, "photo", op, err)
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "the server has no room for photos right now"})
	case errors.Is(err, context.DeadlineExceeded):
		logError(c, "photo", op, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "the server is busy, please try again"})
	default:
		logError(c, "photo", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "photo operation failed"})
	}
}
