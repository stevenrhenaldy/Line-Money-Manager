package controller

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CategoryController struct {
	refRepo *repository.ReferenceRepository
}

func NewCategoryController(refRepo *repository.ReferenceRepository) *CategoryController {
	return &CategoryController{refRepo: refRepo}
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

	categories, err := ctrl.refRepo.ListCategoriesForUser(c.Request.Context(), middleware.GetAuthUserID(c), txType)
	if err != nil {
		log.Printf("[category] list error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load categories"})
		return
	}

	c.JSON(http.StatusOK, categories)
}

func (ctrl *CategoryController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req dto.CreateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "category name cannot be empty"})
		return
	}

	cat, err := ctrl.refRepo.CreateUserCategory(c.Request.Context(), userID, req.Type, req.Name, req.Aliases)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			c.JSON(http.StatusConflict, gin.H{"error": "category already exists"})
			return
		}
		log.Printf("[category] create error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create category"})
		return
	}

	c.JSON(http.StatusCreated, cat)
}

func (ctrl *CategoryController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	catID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || catID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category id"})
		return
	}

	deleted, err := ctrl.refRepo.DeleteUserCategory(c.Request.Context(), userID, catID)
	if err != nil {
		log.Printf("[category] delete error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete category"})
		return
	}
	if deleted == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "category not found or cannot be deleted"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}
