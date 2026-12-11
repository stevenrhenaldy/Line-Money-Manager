package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// A malformed note id gets the same 404 as a note that does not exist, and the request
// never reaches the service (the controller here has no service, so a call would panic).
func TestNoteController_MalformedIDIsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := NewNoteController(nil)
	r := gin.New()
	r.GET("/notes/:id", ctrl.Get)
	r.PUT("/notes/:id", ctrl.Update)
	r.POST("/notes/:id/archive", ctrl.Archive)
	r.DELETE("/notes/:id", ctrl.Delete)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/notes/42"},
		{http.MethodGet, "/notes/not-a-uuid"},
		{http.MethodPut, "/notes/1"},
		{http.MethodPost, "/notes/0/archive"},
		{http.MethodDelete, "/notes/7"},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"pinned":true}`))
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s: status = %d, want 404 (body %s)", tc.method, tc.path, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "note not found") {
			t.Errorf("%s %s: body = %s, want note not found", tc.method, tc.path, w.Body.String())
		}
	}
}
