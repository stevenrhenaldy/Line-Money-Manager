package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

type DebtController struct {
	svc *service.DebtService
}

func NewDebtController(svc *service.DebtService) *DebtController {
	return &DebtController{svc: svc}
}

func (ctrl *DebtController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if status != "" && status != "open" && status != "settled" && status != "all" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status, must be open, settled, or all"})
		return
	}

	resp, err := ctrl.svc.List(c.Request.Context(), userID, status)
	if err != nil {
		logError(c, "debt", "list debts", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load debts"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *DebtController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.CreateDebtRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.Create(c.Request.Context(), userID, req)
	if err != nil {
		handleDebtError(c, "create debt", err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (ctrl *DebtController) Get(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	debtID, ok := parseIDParam(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.Get(c.Request.Context(), userID, debtID)
	if err != nil {
		handleDebtError(c, "get debt", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *DebtController) Update(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	debtID, ok := parseIDParam(c)
	if !ok {
		return
	}

	var req dto.UpdateDebtRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.Update(c.Request.Context(), userID, debtID, req)
	if err != nil {
		handleDebtError(c, "update debt", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *DebtController) RecordPayment(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	debtID, ok := parseIDParam(c)
	if !ok {
		return
	}

	var req dto.RecordDebtPaymentRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.RecordPayment(c.Request.Context(), userID, debtID, req)
	if err != nil {
		handleDebtError(c, "record debt payment", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *DebtController) WriteOff(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	debtID, ok := parseIDParam(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.WriteOffAsExpense(c.Request.Context(), userID, debtID)
	if err != nil {
		handleDebtError(c, "write off debt", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *DebtController) SplitBill(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.SplitBillRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := ctrl.svc.SplitBill(c.Request.Context(), userID, req)
	if err != nil {
		handleDebtError(c, "split bill", err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

func (ctrl *DebtController) UndoSplit(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	expenseID, ok := parseIDParam(c)
	if !ok {
		return
	}

	if err := ctrl.svc.UndoSplit(c.Request.Context(), userID, expenseID); err != nil {
		handleDebtError(c, "undo split", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (ctrl *DebtController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	debtID, ok := parseIDParam(c)
	if !ok {
		return
	}

	if err := ctrl.svc.Delete(c.Request.Context(), userID, debtID); err != nil {
		handleDebtError(c, "delete debt", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func handleDebtError(c *gin.Context, action string, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "debt not found"})
	case errors.Is(err, service.ErrInvalidDebtDirection),
		errors.Is(err, service.ErrInvalidCounterparty),
		errors.Is(err, service.ErrInvalidDate),
		errors.Is(err, service.ErrInvalidPaymentAmount),
		errors.Is(err, service.ErrInvalidDebtAmount),
		errors.Is(err, service.ErrInvalidCategoryType),
		errors.Is(err, service.ErrSplitAmounts),
		errors.Is(err, service.ErrSplitTooSmall),
		errors.Is(err, service.ErrTooManyPeople),
		errors.Is(err, repository.ErrSplitHasPayments),
		errors.Is(err, repository.ErrDebtAmountBelowPaid),
		errors.Is(err, repository.ErrDebtAlreadySettled),
		errors.Is(err, repository.ErrPaymentExceedsRemaining):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		logError(c, "debt", action, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "debt operation failed"})
	}
}
