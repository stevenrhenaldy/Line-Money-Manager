package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

type ReviewController struct {
	svc *service.ReviewService
}

func NewReviewController(svc *service.ReviewService) *ReviewController {
	return &ReviewController{svc: svc}
}

func (ctrl *ReviewController) List(c *gin.Context) {
	resp, err := ctrl.svc.List(c.Request.Context(), middleware.GetAuthUserID(c))
	if err != nil {
		handleTransactionError(c, "list transactions to review", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *ReviewController) Apply(c *gin.Context) {
	var req dto.ApplyReviewRequest
	if !bindJSON(c, &req) {
		return
	}
	resp, err := ctrl.svc.Apply(c.Request.Context(), middleware.GetAuthUserID(c), req)
	if err != nil {
		handleTransactionError(c, "apply review", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *ReviewController) Undo(c *gin.Context) {
	var req dto.ReviewUndo
	if !bindJSON(c, &req) {
		return
	}
	affected, err := ctrl.svc.Undo(c.Request.Context(), middleware.GetAuthUserID(c), req)
	if err != nil {
		handleTransactionError(c, "undo review", err)
		return
	}
	c.JSON(http.StatusOK, dto.BulkActionResponse{Affected: affected})
}
