package controller

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
)

func logError(c *gin.Context, component, op string, err error) {
	slog.Error("controller error",
		"component", component,
		"op", op,
		"request_id", middleware.GetRequestID(c),
		"user_id", middleware.GetAuthUserID(c),
		"path", c.Request.URL.Path,
		"error", err,
	)
}

func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return false
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
		return false
	}
	return true
}

// parseUUIDParam reads a UUID path parameter. A malformed id gets the same 404 as a
// record that does not exist, so the response never reveals more than a missing record.
func parseUUIDParam(c *gin.Context, notFound string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
		return uuid.Nil, false
	}
	return id, true
}

func parseYearMonthQuery(c *gin.Context) (int, int, bool) {
	var year, month int

	if yearStr := strings.TrimSpace(c.Query("year")); yearStr != "" {
		parsed, err := strconv.Atoi(yearStr)
		if err != nil || parsed < 2000 || parsed > 2100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid year, must be between 2000 and 2100"})
			return 0, 0, false
		}
		year = parsed
	}

	if monthStr := strings.TrimSpace(c.Query("month")); monthStr != "" {
		parsed, err := strconv.Atoi(monthStr)
		if err != nil || parsed < 1 || parsed > 12 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid month, must be between 1 and 12"})
			return 0, 0, false
		}
		month = parsed
	}

	return year, month, true
}
