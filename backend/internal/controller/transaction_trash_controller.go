package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

type TransactionTrashController struct {
	svc *service.TransactionTrashService
}

func NewTransactionTrashController(svc *service.TransactionTrashService) *TransactionTrashController {
	return &TransactionTrashController{svc: svc}
}

func (ctrl *TransactionTrashController) List(c *gin.Context) {
	resp, err := ctrl.svc.List(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		handleTransactionError(c, "list transaction trash", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *TransactionTrashController) Restore(c *gin.Context) {
	var req dto.RestoreTransactionsRequest
	if !bindJSON(c, &req) {
		return
	}
	affected, err := ctrl.svc.Restore(c.Request.Context(), middleware.GetAuthUserID(c), req.IDs)
	if err != nil {
		handleTransactionError(c, "restore transactions", err)
		return
	}
	c.JSON(http.StatusOK, dto.BulkActionResponse{Affected: affected})
}

// DeleteForever removes a transaction that is already in Trash.
func (ctrl *TransactionTrashController) DeleteForever(c *gin.Context) {
	txID, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := ctrl.svc.DeleteForever(c.Request.Context(), middleware.GetAuthUserID(c), txID); err != nil {
		handleTransactionError(c, "delete transaction forever", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (ctrl *TransactionTrashController) Empty(c *gin.Context) {
	affected, err := ctrl.svc.Empty(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		handleTransactionError(c, "empty transaction trash", err)
		return
	}
	c.JSON(http.StatusOK, dto.BulkActionResponse{Affected: affected})
}
