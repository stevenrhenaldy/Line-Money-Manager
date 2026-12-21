package bot

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestBuildLanguagePrompt(t *testing.T) {
	t.Run("empty languages falls back to text message", func(t *testing.T) {
		msg := buildLanguagePrompt("en", nil)
		txt, ok := msg.(*messaging_api.TextMessage)
		if !ok {
			t.Fatalf("expected *messaging_api.TextMessage, got %T", msg)
		}
		if txt.Text == "" {
			t.Fatal("expected non-empty fallback text")
		}
	})

	t.Run("caps actions at 4 for ButtonsTemplate", func(t *testing.T) {
		langs := make([]model.Language, 6)
		for i := range langs {
			langs[i] = model.Language{ID: testutil.UUID(i + 1), Code: fmt.Sprintf("l%d", i), Name: fmt.Sprintf("Lang %d", i)}
		}
		msg := buildLanguagePrompt("en", langs)
		tmpl, ok := msg.(*messaging_api.TemplateMessage)
		if !ok {
			t.Fatalf("expected *messaging_api.TemplateMessage, got %T", msg)
		}
		btn, ok := tmpl.Template.(*messaging_api.ButtonsTemplate)
		if !ok {
			t.Fatalf("expected *messaging_api.ButtonsTemplate, got %T", tmpl.Template)
		}
		if len(btn.Actions) != 4 {
			t.Fatalf("len(Actions) = %d, want 4", len(btn.Actions))
		}
	})
}

func TestBuildCurrencyPrompt(t *testing.T) {
	t.Run("empty currencies omits QuickReply", func(t *testing.T) {
		msg := buildCurrencyPrompt("en", nil)
		txt, ok := msg.(*messaging_api.TextMessage)
		if !ok {
			t.Fatalf("expected *messaging_api.TextMessage, got %T", msg)
		}
		if txt.QuickReply != nil {
			t.Fatalf("expected nil QuickReply when currencies empty, got %+v", txt.QuickReply)
		}
	})

	t.Run("caps QuickReply items at 13", func(t *testing.T) {
		curs := make([]model.Currency, 16)
		for i := range curs {
			curs[i] = model.Currency{ID: testutil.UUID(i + 1), Code: fmt.Sprintf("C%02d", i), Symbol: "$"}
		}
		msg := buildCurrencyPrompt("en", curs)
		txt, ok := msg.(*messaging_api.TextMessage)
		if !ok || txt.QuickReply == nil {
			t.Fatalf("expected TextMessage with QuickReply, got %T", msg)
		}
		if len(txt.QuickReply.Items) != 13 {
			t.Fatalf("len(Items) = %d, want 13", len(txt.QuickReply.Items))
		}
	})
}

func TestBuildCategoryQuickReply(t *testing.T) {
	t.Run("empty categories omits QuickReply", func(t *testing.T) {
		msg := buildCategoryQuickReply("en", nil)
		txt, ok := msg.(*messaging_api.TextMessage)
		if !ok {
			t.Fatalf("expected *messaging_api.TextMessage, got %T", msg)
		}
		if txt.QuickReply != nil {
			t.Fatalf("expected nil QuickReply when categories empty, got %+v", txt.QuickReply)
		}
	})

	t.Run("caps QuickReply items at 13", func(t *testing.T) {
		cats := make([]model.Category, 16)
		for i := range cats {
			cats[i] = model.Category{ID: testutil.UUID(i + 1), Name: fmt.Sprintf("cat-%d", i)}
		}
		msg := buildCategoryQuickReply("en", cats)
		txt, ok := msg.(*messaging_api.TextMessage)
		if !ok || txt.QuickReply == nil {
			t.Fatalf("expected TextMessage with QuickReply, got %T", msg)
		}
		if len(txt.QuickReply.Items) != 13 {
			t.Fatalf("len(Items) = %d, want 13", len(txt.QuickReply.Items))
		}
	})
}

func TestBuildTimezonePrompt(t *testing.T) {
	msg := buildTimezonePrompt("en")
	txt, ok := msg.(*messaging_api.TextMessage)
	if !ok || txt.QuickReply == nil {
		t.Fatalf("expected *messaging_api.TextMessage with QuickReply, got %T", msg)
	}
	if n := len(txt.QuickReply.Items); n < 1 || n > 13 {
		t.Fatalf("len(Items) = %d, want 1..13", n)
	}
	for i, item := range txt.QuickReply.Items {
		act, ok := item.Action.(*messaging_api.PostbackAction)
		if !ok {
			t.Fatalf("item[%d] Action = %T, want *messaging_api.PostbackAction", i, item.Action)
		}
		if utf8.RuneCountInString(act.Label) > 20 {
			t.Fatalf("item[%d] Label %q exceeds 20-rune LINE QuickReply limit", i, act.Label)
		}
		var payload struct {
			Timezone string `json:"timezone"`
		}
		if err := json.Unmarshal([]byte(act.Data), &payload); err != nil {
			t.Fatalf("item[%d] Data unmarshal failed: %v", i, err)
		}
		if payload.Timezone == "" {
			t.Fatalf("item[%d] empty timezone", i)
		}
		if _, err := time.LoadLocation(payload.Timezone); err != nil {
			t.Fatalf("item[%d] invalid IANA timezone %q: %v", i, payload.Timezone, err)
		}
	}
}
