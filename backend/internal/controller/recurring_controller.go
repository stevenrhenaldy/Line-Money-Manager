package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type RecurringController struct {
	recurringSvc *service.RecurringService
}

func NewRecurringController(recurringSvc *service.RecurringService) *RecurringController {
	return &RecurringController{recurringSvc: recurringSvc}
}

func (ctrl *RecurringController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	items, err := ctrl.recurringSvc.List(c.Request.Context(), userID)
	if err != nil {
		handleRecurringError(c, "list recurring transactions", err)
		return
	}

	c.JSON(http.StatusOK, items)
}

func (ctrl *RecurringController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.CreateRecurringRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.recurringSvc.Create(c.Request.Context(), userID, req)
	if err != nil {
		handleRecurringError(c, "create recurring transaction", err)
		return
	}

	c.JSON(http.StatusCreated, item)
}

func (ctrl *RecurringController) Toggle(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recurring id"})
		return
	}

	var req dto.ToggleRecurringRequest
	if !bindJSON(c, &req) {
		return
	}

	if err := ctrl.recurringSvc.SetActive(c.Request.Context(), userID, id, *req.Active); err != nil {
		handleRecurringError(c, "toggle recurring transaction", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "updated", "active": *req.Active})
}

func (ctrl *RecurringController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recurring id"})
		return
	}

	if err := ctrl.recurringSvc.Delete(c.Request.Context(), userID, id); err != nil {
		handleRecurringError(c, "delete recurring transaction", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func handleRecurringError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidRecurringSchedule),
		errors.Is(err, service.ErrInvalidRecurringCategory),
		errors.Is(err, service.ErrInvalidRecurringAmount):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "recurring transaction or category not found"})
	default:
		logError(c, "recurring", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
