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

type LedgerController struct {
	svc *service.LedgerService
}

func NewLedgerController(svc *service.LedgerService) *LedgerController {
	return &LedgerController{svc: svc}
}

func (ctrl *LedgerController) List(c *gin.Context) {
	resp, err := ctrl.svc.List(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		handleLedgerError(c, "list ledgers", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *LedgerController) Create(c *gin.Context) {
	var req dto.CreateLedgerRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := ctrl.svc.Create(c.Request.Context(), middleware.GetAuthUserID(c), req)
	if err != nil {
		handleLedgerError(c, "create ledger", err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (ctrl *LedgerController) Update(c *gin.Context) {
	ledgerID, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req dto.UpdateLedgerRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := ctrl.svc.Update(c.Request.Context(), middleware.GetAuthUserID(c), ledgerID, req)
	if err != nil {
		handleLedgerError(c, "update ledger", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *LedgerController) Activate(c *gin.Context) {
	ledgerID, ok := parseIDParam(c)
	if !ok {
		return
	}
	item, err := ctrl.svc.Activate(c.Request.Context(), middleware.GetAuthUserID(c), ledgerID)
	if err != nil {
		handleLedgerError(c, "activate ledger", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// SetLineDefault makes a ledger the one LINE chat saves to.
func (ctrl *LedgerController) SetLineDefault(c *gin.Context) {
	ledgerID, ok := parseIDParam(c)
	if !ok {
		return
	}
	item, err := ctrl.svc.SetLineDefault(c.Request.Context(), middleware.GetAuthUserID(c), ledgerID)
	if err != nil {
		handleLedgerError(c, "set LINE ledger", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func handleLedgerError(c *gin.Context, action string, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "ledger not found"})
	case errors.Is(err, service.ErrInvalidLedgerName),
		errors.Is(err, service.ErrInvalidLedgerCurrency),
		errors.Is(err, service.ErrLedgerLimitReached),
		errors.Is(err, service.ErrLedgerArchived),
		errors.Is(err, service.ErrCannotArchiveActiveLedger),
		errors.Is(err, service.ErrCannotArchiveLineLedger):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		logError(c, "ledger", action, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ledger operation failed"})
	}
}
