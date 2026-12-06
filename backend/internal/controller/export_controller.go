package controller

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ExportController struct {
	exportService *service.ExportService
}

func NewExportController(exportService *service.ExportService) *ExportController {
	return &ExportController{exportService: exportService}
}

func (ctrl *ExportController) Export(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.ExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
		return
	}

	if err := ctrl.exportService.ExportAndEmail(c.Request.Context(), userID, req); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidDate):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		default:
			log.Printf("[export] export error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export transactions"})
		}
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"message": fmt.Sprintf("Export queued and will be emailed to %s", req.Email)})
}

func (ctrl *ExportController) Download(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "xlsx")))

	var (
		buf         *bytes.Buffer
		filename    string
		contentType string
		err         error
	)

	switch format {
	case "xlsx":
		buf, filename, err = ctrl.exportService.BuildExcel(c.Request.Context(), userID, startDate, endDate)
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "csv":
		buf, filename, err = ctrl.exportService.BuildCSV(c.Request.Context(), userID, startDate, endDate)
		contentType = "text/csv; charset=utf-8"
	case "pdf":
		buf, filename, err = ctrl.exportService.BuildPDF(c.Request.Context(), userID, startDate, endDate)
		contentType = "application/pdf"
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid format, must be xlsx, csv, or pdf"})
		return
	}

	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidDate):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		default:
			log.Printf("[export] download error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export transactions"})
		}
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, contentType, buf.Bytes())
}
