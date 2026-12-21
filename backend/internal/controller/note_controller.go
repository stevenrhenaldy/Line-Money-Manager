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

type NoteController struct {
	svc *service.NoteService
}

func NewNoteController(svc *service.NoteService) *NoteController {
	return &NoteController{svc: svc}
}

func (ctrl *NoteController) List(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	limit := 0
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid limit, must be a positive number"})
			return
		}
		limit = parsed
	}

	resp, err := ctrl.svc.List(c.Request.Context(), userID, service.NoteListFilter{
		View:   strings.ToLower(strings.TrimSpace(c.Query("view"))),
		Query:  c.Query("q"),
		Tag:    c.Query("tag"),
		Cursor: strings.TrimSpace(c.Query("cursor")),
		Limit:  limit,
	})
	if err != nil {
		handleNoteError(c, "list notes", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Get returns one note in any state, including Trash.
func (ctrl *NoteController) Get(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.Get(c.Request.Context(), userID, noteID)
	if err != nil {
		handleNoteError(c, "get note", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *NoteController) Create(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	var req dto.CreateNoteRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.CreateNote(c.Request.Context(), userID, req.Body, req.Tags, model.NoteSourceWeb)
	if err != nil {
		handleNoteError(c, "create note", err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (ctrl *NoteController) Update(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	var req dto.UpdateNoteRequest
	if !bindJSON(c, &req) {
		return
	}

	item, err := ctrl.svc.UpdateNote(c.Request.Context(), userID, noteID, req)
	if err != nil {
		handleNoteError(c, "update note", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *NoteController) Archive(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.Archive(c.Request.Context(), userID, noteID)
	if err != nil {
		handleNoteError(c, "archive note", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (ctrl *NoteController) Unarchive(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.Unarchive(c.Request.Context(), userID, noteID)
	if err != nil {
		handleNoteError(c, "unarchive note", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// Delete moves the note to Trash.
func (ctrl *NoteController) Delete(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	if err := ctrl.svc.Trash(c.Request.Context(), userID, noteID); err != nil {
		handleNoteError(c, "trash note", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (ctrl *NoteController) Restore(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	item, err := ctrl.svc.Restore(c.Request.Context(), userID, noteID)
	if err != nil {
		handleNoteError(c, "restore note", err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// DeletePermanent removes a note that is already in Trash.
func (ctrl *NoteController) DeletePermanent(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)
	noteID, ok := parseNoteID(c)
	if !ok {
		return
	}

	if err := ctrl.svc.DeleteForever(c.Request.Context(), userID, noteID); err != nil {
		handleNoteError(c, "delete note forever", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// EmptyTrash removes every note in the user's Trash.
func (ctrl *NoteController) EmptyTrash(c *gin.Context) {
	userID := middleware.GetAuthUserID(c)

	deleted, err := ctrl.svc.EmptyTrash(c.Request.Context(), userID)
	if err != nil {
		handleNoteError(c, "empty note trash", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}

// parseNoteID reads the note id from the path. A malformed id gets the same 404 as a
// note that does not exist, so the response never reveals anything about other notes.
func parseNoteID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "note not found"})
		return uuid.Nil, false
	}
	return id, true
}

func handleNoteError(c *gin.Context, action string, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "note not found"})
	case errors.Is(err, service.ErrNoteBodyEmpty),
		errors.Is(err, service.ErrNoteBodyTooLong),
		errors.Is(err, service.ErrInvalidNoteView),
		errors.Is(err, service.ErrInvalidNoteCursor),
		errors.Is(err, service.ErrInvalidNoteSource):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrNotePinnedArchived),
		errors.Is(err, service.ErrNoteNotInTrash):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		logError(c, "note", action, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "note operation failed"})
	}
}
