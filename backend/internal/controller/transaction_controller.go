package controller

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TransactionController struct {
	txService *service.TransactionService
}

func NewTransactionController(txService *service.TransactionService) *TransactionController {
	return &TransactionController{txService: txService}
}

func (ctrl *TransactionController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var year, month int

	if yearStr := c.Query("year"); yearStr != "" {
		parsed, err := strconv.Atoi(yearStr)
		if err != nil || parsed < 2000 || parsed > 2100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid year, must be between 2000 and 2100"})
			return
		}
		year = parsed
	}

	if monthStr := c.Query("month"); monthStr != "" {
		parsed, err := strconv.Atoi(monthStr)
		if err != nil || parsed < 1 || parsed > 12 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid month, must be between 1 and 12"})
			return
		}
		month = parsed
	}

	resp, err := ctrl.txService.ListMonthly(c.Request.Context(), userID, year, month)
	if err != nil {
		handleTransactionError(c, "list monthly transactions", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.CreateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
		return
	}

	tx, err := ctrl.txService.Create(c.Request.Context(), userID, req)
	if err != nil {
		handleTransactionError(c, "create transaction", err)
		return
	}

	c.JSON(http.StatusCreated, tx)
}

func (ctrl *TransactionController) Show(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	txID, ok := parseIDParam(c)
	if !ok {
		return
	}

	item, err := ctrl.txService.GetOwned(c.Request.Context(), userID, txID)
	if err != nil {
		handleTransactionError(c, "get transaction", err)
		return
	}

	c.JSON(http.StatusOK, item)
}

func (ctrl *TransactionController) Update(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	txID, ok := parseIDParam(c)
	if !ok {
		return
	}

	var req dto.UpdateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
		return
	}

	if err := ctrl.txService.UpdateOwned(c.Request.Context(), userID, txID, req); err != nil {
		handleTransactionError(c, "update transaction", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "updated"})
}

func (ctrl *TransactionController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	txID, ok := parseIDParam(c)
	if !ok {
		return
	}

	if err := ctrl.txService.DeleteOwned(c.Request.Context(), userID, txID); err != nil {
		handleTransactionError(c, "delete transaction", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func parseIDParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid transaction id"})
		return 0, false
	}
	return id, true
}

func handleTransactionError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidDate):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "transaction not found"})
	default:
		log.Printf("[transaction] %s error: %v", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
