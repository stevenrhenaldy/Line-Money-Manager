package controller

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

type InvoiceController struct {
	invoiceSvc *service.InvoiceService
}

func NewInvoiceController(invoiceSvc *service.InvoiceService) *InvoiceController {
	return &InvoiceController{invoiceSvc: invoiceSvc}
}

func (ctrl *InvoiceController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	year, startMonth, ok := parseInvoicePeriodQuery(c)
	if !ok {
		return
	}

	resp, err := ctrl.invoiceSvc.ListByPeriod(c.Request.Context(), userID, year, startMonth)
	if err != nil {
		handleInvoiceError(c, "list invoices", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *InvoiceController) GetDraw(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	year, startMonth, ok := parseInvoicePeriodQuery(c)
	if !ok {
		return
	}

	resp, err := ctrl.invoiceSvc.GetDraw(c.Request.Context(), userID, year, startMonth)
	if err != nil {
		handleInvoiceError(c, "get invoice draw", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *InvoiceController) CheckLottery(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.CheckLotteryRequest
	if !bindJSON(c, &req) {
		return
	}

	if req.Year != 0 && (req.Year < 2000 || req.Year > 2100) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid year, must be between 2000 and 2100"})
		return
	}
	if req.StartMonth != 0 && !isValidBiMonthlyStartMonth(req.StartMonth) {
		c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidInvoicePeriod.Error()})
		return
	}

	resp, err := ctrl.invoiceSvc.CheckLottery(c.Request.Context(), userID, req)
	if err != nil {
		handleInvoiceError(c, "check invoice lottery", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *InvoiceController) ImportCSV(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing csv file"})
		return
	}
	if fileHeader.Size > service.MaxInvoiceCSVBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "csv file exceeds maximum size limit"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open csv file"})
		return
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, service.MaxInvoiceCSVBytes+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read csv file"})
		return
	}
	if len(raw) > service.MaxInvoiceCSVBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "csv file exceeds maximum size limit"})
		return
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "csv file is empty"})
		return
	}

	resp, err := ctrl.invoiceSvc.ImportCarrierCSV(c.Request.Context(), userID, raw)
	if err != nil {
		handleInvoiceError(c, "import carrier csv", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func parseInvoicePeriodQuery(c *gin.Context) (int, int, bool) {
	var year, startMonth int
	if yearStr := strings.TrimSpace(c.Query("year")); yearStr != "" {
		parsed, err := strconv.Atoi(yearStr)
		if err != nil || parsed < 2000 || parsed > 2100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid year, must be between 2000 and 2100"})
			return 0, 0, false
		}
		year = parsed
	}

	if smStr := strings.TrimSpace(c.Query("start_month")); smStr != "" {
		parsed, err := strconv.Atoi(smStr)
		if err != nil || !isValidBiMonthlyStartMonth(parsed) {
			c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidInvoicePeriod.Error()})
			return 0, 0, false
		}
		startMonth = parsed
	}

	return year, startMonth, true
}

func isValidBiMonthlyStartMonth(m int) bool {
	switch m {
	case 1, 3, 5, 7, 9, 11:
		return true
	default:
		return false
	}
}

func handleInvoiceError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrCurrencyNotTWD):
		c.JSON(http.StatusForbidden, gin.H{"error": "Taiwan e-invoice lottery is only available for TWD currency"})
	case errors.Is(err, service.ErrInvalidInvoicePeriod),
		errors.Is(err, service.ErrInvalidWinningNumber),
		errors.Is(err, service.ErrInvalidInvoiceCSV):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
	default:
		logError(c, "invoice", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
