package bot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/metrics"
)

// botEventCount reads one lmm_bot_events_total sample from the metrics exposition.
func botEventCount(t *testing.T, eventType, status string) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metrics.Handler(nil, "")(c)

	prefix := `lmm_bot_events_total{event_type="` + eventType + `",status="` + status + `"} `
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if v, ok := strings.CutPrefix(line, prefix); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				t.Fatalf("parse %q: %v", line, err)
			}
			return n
		}
	}
	return 0
}

// A Service with no userRepo makes handleMessage panic; the batch must still reach the next event.
func TestHandleEventsContainsPanicPerEvent(t *testing.T) {
	svc := &Service{}
	panicBefore := botEventCount(t, "message", "error")
	okBefore := botEventCount(t, "unfollow", "ok")

	events := []webhook.EventInterface{
		webhook.MessageEvent{Source: webhook.UserSource{UserId: "U-panic"}},
		webhook.UnfollowEvent{Source: webhook.UserSource{UserId: "U-after"}},
	}
	svc.HandleEvents(context.Background(), events)

	if got := botEventCount(t, "message", "error") - panicBefore; got != 1 {
		t.Errorf("message/error delta = %d, want 1", got)
	}
	if got := botEventCount(t, "unfollow", "ok") - okBefore; got != 1 {
		t.Errorf("unfollow/ok delta = %d, want 1 (event after the panic must still be processed)", got)
	}
}
