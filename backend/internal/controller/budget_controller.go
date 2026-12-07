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

type BudgetController struct {
	budgetSvc *service.BudgetService
}

func NewBudgetController(budgetSvc *service.BudgetService) *BudgetController {
	return &BudgetController{budgetSvc: budgetSvc}
}

func (ctrl *BudgetController) GetStatus(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	year, month, ok := parseYearMonthQuery(c)
	if !ok {
		return
	}

	resp, err := ctrl.budgetSvc.GetStatus(c.Request.Context(), userID, year, month)
	if err != nil {
		handleBudgetError(c, "get budget status", err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *BudgetController) Upsert(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	var req dto.UpsertBudgetRequest
	if !bindJSON(c, &req) {
		return
	}

	budget, err := ctrl.budgetSvc.Upsert(c.Request.Context(), userID, req)
	if err != nil {
		handleBudgetError(c, "upsert budget", err)
		return
	}

	c.JSON(http.StatusOK, budget)
}

func (ctrl *BudgetController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid budget id"})
		return
	}

	if err := ctrl.budgetSvc.Delete(c.Request.Context(), userID, id); err != nil {
		handleBudgetError(c, "delete budget", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func handleBudgetError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidBudgetAmount),
		errors.Is(err, service.ErrInvalidBudgetCategory):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "budget or category not found"})
	default:
		logError(c, "budget", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
