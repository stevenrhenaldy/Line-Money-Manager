package bot

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestIsLedgerCommand(t *testing.T) {
	for _, text := range []string{"ledger", " Ledger ", "/ledger", "!ledger", "帳本", "buku"} {
		if !isLedgerCommand(text) {
			t.Errorf("isLedgerCommand(%q) = false, want true", text)
		}
	}
	// A purchase like "buku 50000" (a book) must still go to quick entry.
	for _, text := range []string{"buku 50000", "ledger 12", "ledgers"} {
		if isLedgerCommand(text) {
			t.Errorf("isLedgerCommand(%q) = true, want false", text)
		}
	}
}

func TestBuildLedgerSwitchMessage(t *testing.T) {
	ledgers := []dto.LedgerItem{
		{ID: testutil.UUID(1), DisplayName: "TWD", Active: true},
		{ID: testutil.UUID(2), DisplayName: "Bali trip with the whole family"},
		{ID: testutil.UUID(3), DisplayName: ""},
		{ID: testutil.UUID(4), DisplayName: "JPY", LineDefault: true},
	}
	msg := buildLedgerSwitchMessage("en", "JPY", ledgers)
	if !strings.Contains(msg.Text, "JPY") {
		t.Fatalf("text %q should name the current ledger", msg.Text)
	}
	items := msg.QuickReply.Items
	if len(items) != 3 {
		t.Fatalf("got %d quick replies, want 3 (only the LINE ledger is left out, not the app's)", len(items))
	}

	first := items[0].Action.(*messaging_api.PostbackAction)
	if utf8.RuneCountInString(first.Label) > maxQuickReplyLabel {
		t.Fatalf("label %q is longer than LINE's %d-character limit", first.Label, maxQuickReplyLabel)
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(first.Data), &data); err != nil {
		t.Fatalf("postback data: %v", err)
	}
	if data["action"] != ledgerSwitchAction || data[ledgerSwitchIDField] != testutil.UUID(1).String() {
		t.Fatalf("postback data = %v", data)
	}

	unnamed := items[2].Action.(*messaging_api.PostbackAction)
	if unnamed.Label != "Main" {
		t.Fatalf("unnamed ledger label = %q, want the localized default", unnamed.Label)
	}
}
