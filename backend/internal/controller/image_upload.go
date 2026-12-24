package controller

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
)

// readImageUpload reads the "file" of a multipart request, up to the image size limit. It answers
// the request itself and returns false when there is no usable file.
func readImageUpload(c *gin.Context) ([]byte, bool) {
	raw, err := readUploadedFile(c, "file", imagetool.MaxBytes)
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr), errors.Is(err, imagetool.ErrTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image exceeds 8 MiB limit"})
	case err != nil:
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or unreadable image file"})
	case len(bytes.TrimSpace(raw)) == 0:
		c.JSON(http.StatusBadRequest, gin.H{"error": "image is empty"})
	default:
		return raw, true
	}
	return nil, false
}

func readUploadedFile(c *gin.Context, field string, limit int64) ([]byte, error) {
	header, err := c.FormFile(field)
	if err != nil {
		return nil, err
	}
	if header.Size > limit {
		return nil, imagetool.ErrTooLarge
	}
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}
