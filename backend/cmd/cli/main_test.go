package main

import (
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func TestBuildRichMenuV2Request(t *testing.T) {
	req := buildRichMenuV2Request("https://liff.line.me/1234567890-test/")

	if req.Size.Width != 2500 || req.Size.Height != 625 {
		t.Fatalf("unexpected rich menu size: %dx%d", req.Size.Width, req.Size.Height)
	}
	if len(req.Areas) != 4 {
		t.Fatalf("expected 4 areas, got %d", len(req.Areas))
	}

	expectedPostbacks := []string{
		`{"action":"income"}`,
		`{"action":"expense"}`,
		`{"action":"report"}`,
	}
	for i, wantData := range expectedPostbacks {
		area := req.Areas[i]
		if area.Bounds.X != int64(i*625) || area.Bounds.Width != 625 || area.Bounds.Height != 625 {
			t.Fatalf("area %d unexpected bounds: %+v", i, area.Bounds)
		}
		pb, ok := area.Action.(*messaging_api.PostbackAction)
		if !ok {
			t.Fatalf("area %d expected PostbackAction, got %T", i, area.Action)
		}
		if pb.Data != wantData {
			t.Fatalf("area %d expected data %s, got %s", i, wantData, pb.Data)
		}
	}

	settingsArea := req.Areas[3]
	if settingsArea.Bounds.X != 1875 || settingsArea.Bounds.Width != 625 {
		t.Fatalf("settings area unexpected bounds: %+v", settingsArea.Bounds)
	}
	uriAct, ok := settingsArea.Action.(*messaging_api.UriAction)
	if !ok {
		t.Fatalf("settings area expected UriAction, got %T", settingsArea.Action)
	}
	if uriAct.Uri != "https://liff.line.me/1234567890-test/#/settings" {
		t.Fatalf("unexpected settings URI: %s", uriAct.Uri)
	}
}
