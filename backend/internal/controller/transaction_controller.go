package controller

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/atRestaurant/line-money-manager/backend/internal/service/receipt"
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
	year, month, ok := parseYearMonthQuery(c)
	if !ok {
		return
	}

	resp, err := ctrl.txService.ListMonthly(c.Request.Context(), userID, year, month)
	if err != nil {
		handleTransactionError(c, "list monthly transactions", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionController) Analytics(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	year, month, ok := parseYearMonthQuery(c)
	if !ok {
		return
	}

	resp, err := ctrl.txService.GetAnalytics(c.Request.Context(), userID, year, month)
	if err != nil {
		handleTransactionError(c, "get transaction analytics", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionController) Trends(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	months := 6
	if monthsStr := strings.TrimSpace(c.Query("months")); monthsStr != "" {
		parsed, err := strconv.Atoi(monthsStr)
		if err != nil || parsed < 1 || parsed > 12 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid months, must be between 1 and 12"})
			return
		}
		months = parsed
	}

	resp, err := ctrl.txService.GetTrends(c.Request.Context(), userID, months)
	if err != nil {
		handleTransactionError(c, "get transaction trends", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionController) Search(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter 'q' is required"})
		return
	}

	var txType *model.TransactionType
	if typeStr := strings.TrimSpace(c.Query("type")); typeStr != "" {
		parsed, err := strconv.Atoi(typeStr)
		if err != nil || (parsed != int(model.TypeIncome) && parsed != int(model.TypeExpense)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid type, must be 1 or 2"})
			return
		}
		t := model.TransactionType(parsed)
		txType = &t
	}

	var categoryID *uint64
	if catStr := strings.TrimSpace(c.Query("category_id")); catStr != "" {
		parsed, err := strconv.ParseUint(catStr, 10, 64)
		if err != nil || parsed == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category_id"})
			return
		}
		categoryID = &parsed
	}

	limit := 50
	if limitStr := strings.TrimSpace(c.Query("limit")); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed < 1 || parsed > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid limit, must be between 1 and 100"})
			return
		}
		limit = parsed
	}

	resp, err := ctrl.txService.Search(c.Request.Context(), userID, q, txType, categoryID, limit)
	if err != nil {
		handleTransactionError(c, "search transactions", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.CreateTransactionRequest
	if !bindJSON(c, &req) {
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
	if !bindJSON(c, &req) {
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

func (ctrl *TransactionController) BulkRecategorize(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.BulkRecategorizeRequest
	if !bindJSON(c, &req) {
		return
	}

	affected, err := ctrl.txService.BulkRecategorize(c.Request.Context(), userID, req)
	if err != nil {
		handleTransactionError(c, "bulk recategorize transactions", err)
		return
	}

	c.JSON(http.StatusOK, dto.BulkActionResponse{Affected: affected})
}

func (ctrl *TransactionController) BulkDelete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.BulkDeleteRequest
	if !bindJSON(c, &req) {
		return
	}

	affected, err := ctrl.txService.BulkDelete(c.Request.Context(), userID, req)
	if err != nil {
		handleTransactionError(c, "bulk delete transactions", err)
		return
	}

	c.JSON(http.StatusOK, dto.BulkActionResponse{Affected: affected})
}

func (ctrl *TransactionController) ScanReceipt(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing receipt image file"})
		return
	}
	if fileHeader.Size > receipt.MaxReceiptBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "receipt image exceeds 8 MiB limit"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open receipt image"})
		return
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, receipt.MaxReceiptBytes+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read receipt image"})
		return
	}
	if len(raw) > receipt.MaxReceiptBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "receipt image exceeds 8 MiB limit"})
		return
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "receipt image is empty"})
		return
	}

	resp, err := ctrl.txService.ScanReceipt(c.Request.Context(), userID, raw)
	if err != nil {
		switch {
		case errors.Is(err, receipt.ErrScannerUnavailable):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "receipt scanner is unavailable"})
		case errors.Is(err, receipt.ErrReceiptTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "receipt image exceeds 8 MiB limit"})
		case errors.Is(err, receipt.ErrUnsupportedImage):
			c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported receipt image format"})
		case errors.Is(err, receipt.ErrNoReceiptDetected):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "could not detect receipt details from image"})
		default:
			logError(c, "transaction", "scan receipt", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}

	c.JSON(http.StatusOK, resp)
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
	case errors.Is(err, service.ErrInvalidDate),
		errors.Is(err, service.ErrInvalidCategoryType),
		errors.Is(err, service.ErrLedgerUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "transaction not found"})
	default:
		logError(c, "transaction", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
