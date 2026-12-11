package main

import (
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func TestBuildRichMenuRequest(t *testing.T) {
	req := buildRichMenuRequest("Money Manager Menu Dark", "https://liff.line.me/1234567890-test/")

	if req.Name != "Money Manager Menu Dark" {
		t.Fatalf("unexpected rich menu name: %s", req.Name)
	}
	if req.Size.Width != 2500 || req.Size.Height != 1000 {
		t.Fatalf("unexpected rich menu size: %dx%d", req.Size.Width, req.Size.Height)
	}
	if len(req.Areas) != 5 {
		t.Fatalf("expected 5 areas, got %d", len(req.Areas))
	}

	expectedPostbacks := []struct {
		x, width int64
		data     string
	}{
		{0, 636, `{"action":"income"}`},
		{636, 614, `{"action":"expense"}`},
		{1250, 616, `{"action":"report"}`},
	}
	for i, want := range expectedPostbacks {
		area := req.Areas[i]
		if area.Bounds.X != want.x || area.Bounds.Width != want.width || area.Bounds.Y != 0 || area.Bounds.Height != 648 {
			t.Fatalf("area %d unexpected bounds: %+v", i, area.Bounds)
		}
		pb, ok := area.Action.(*messaging_api.PostbackAction)
		if !ok {
			t.Fatalf("area %d expected PostbackAction, got %T", i, area.Action)
		}
		if pb.Data != want.data {
			t.Fatalf("area %d expected data %s, got %s", i, want.data, pb.Data)
		}
	}

	settingsArea := req.Areas[3]
	if settingsArea.Bounds.X != 1866 || settingsArea.Bounds.Width != 634 {
		t.Fatalf("settings area unexpected bounds: %+v", settingsArea.Bounds)
	}
	settingsAct, ok := settingsArea.Action.(*messaging_api.UriAction)
	if !ok {
		t.Fatalf("settings area expected UriAction, got %T", settingsArea.Action)
	}
	if settingsAct.Uri != "https://liff.line.me/1234567890-test/#/settings" {
		t.Fatalf("unexpected settings URI: %s", settingsAct.Uri)
	}

	dashboardArea := req.Areas[4]
	if dashboardArea.Bounds.X != 0 || dashboardArea.Bounds.Y != 648 || dashboardArea.Bounds.Width != 2500 || dashboardArea.Bounds.Height != 352 {
		t.Fatalf("dashboard area unexpected bounds: %+v", dashboardArea.Bounds)
	}
	dashAct, ok := dashboardArea.Action.(*messaging_api.UriAction)
	if !ok {
		t.Fatalf("dashboard area expected UriAction, got %T", dashboardArea.Action)
	}
	if dashAct.Uri != "https://liff.line.me/1234567890-test/" {
		t.Fatalf("unexpected dashboard URI: %s", dashAct.Uri)
	}
}
