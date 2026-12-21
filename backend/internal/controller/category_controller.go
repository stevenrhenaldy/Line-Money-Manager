package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

type CategoryController struct {
	catSvc *service.CategoryService
}

func NewCategoryController(catSvc *service.CategoryService) *CategoryController {
	return &CategoryController{catSvc: catSvc}
}

func (ctrl *CategoryController) List(c *gin.Context) {
	var txType *model.TransactionType
	if typeStr := c.Query("type"); typeStr != "" {
		parsed, err := strconv.Atoi(typeStr)
		if err != nil || (parsed != int(model.TypeIncome) && parsed != int(model.TypeExpense)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category type, must be 1 or 2"})
			return
		}
		t := model.TransactionType(parsed)
		txType = &t
	}

	categories, err := ctrl.catSvc.ListForUser(c.Request.Context(), middleware.GetAuthUserID(c), txType)
	if err != nil {
		logError(c, "category", "list categories", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load categories"})
		return
	}

	c.JSON(http.StatusOK, categories)
}

func (ctrl *CategoryController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req dto.CreateCategoryRequest
	if !bindJSON(c, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "category name cannot be empty"})
		return
	}

	cat, err := ctrl.catSvc.CreateCustom(c.Request.Context(), userID, req)
	if err != nil {
		if errors.Is(err, service.ErrCategoryLimitReached) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			c.JSON(http.StatusConflict, gin.H{"error": "category already exists"})
			return
		}
		logError(c, "category", "create category", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create category"})
		return
	}

	c.JSON(http.StatusCreated, cat)
}

func (ctrl *CategoryController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	catID, ok := parseUUIDParam(c, "category not found or cannot be deleted")
	if !ok {
		return
	}

	if err := ctrl.catSvc.DeleteCustom(c.Request.Context(), userID, catID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "category not found or cannot be deleted"})
			return
		}
		logError(c, "category", "delete category", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete category"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}
