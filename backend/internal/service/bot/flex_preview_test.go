package bot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

// TestDumpFlexPreview is a developer tool. It is skipped unless FLEX_PREVIEW_DIR
// is set; then it writes each Flex bubble as JSON so the cards can be checked
// in the LINE Flex Message Simulator. Files are also written under zh-TW/.
func TestDumpFlexPreview(t *testing.T) {
	dir := os.Getenv("FLEX_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set FLEX_PREVIEW_DIR to dump Flex preview JSON")
	}

	const liffURL = "https://liff.line.me/x"
	const symbol = "NT$"
	const decimals = 0

	day := func(y int, m time.Month, d int) *time.Time {
		v := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		return &v
	}

	for _, lang := range []string{"en", "zh-TW"} {
		out := dir
		if lang != "en" {
			out = filepath.Join(dir, lang)
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", out, err)
		}

		cards := []struct {
			name string
			msg  messaging_api.MessageInterface
		}{
			{"receipt-expense", buildReceiptFlex(lang, &model.Transaction{
				ID: testutil.UUID(1), Type: model.TypeExpense, Amount: 300, Date: day(2026, 12, 10),
				Note: "Makan malam rezhao", Category: &model.Category{Name: "food"},
			}, symbol, decimals, liffURL)},
			{"receipt-income", buildReceiptFlex(lang, &model.Transaction{
				ID: testutil.UUID(2), Type: model.TypeIncome, Amount: 64000, Date: day(2026, 12, 1),
				Note: "December salary", Category: &model.Category{Name: "salary"},
			}, symbol, decimals, liffURL)},
			{"receipt-budget-near", buildReceiptFlex(lang, &model.Transaction{
				ID: testutil.UUID(3), Type: model.TypeExpense, Amount: 300, Date: day(2026, 12, 10),
				Note: "Makan malam rezhao", Category: &model.Category{Name: "food"},
			}, symbol, decimals, liffURL,
				i18n.T(lang, "budget_warning_near", "Food", 91.0, symbol, "273", symbol, "300"))},
			{"receipt-budget-over", buildReceiptFlex(lang, &model.Transaction{
				ID: testutil.UUID(4), Type: model.TypeExpense, Amount: 387, Date: day(2026, 12, 9),
				Note: "Winter jacket", Category: &model.Category{Name: "shopping"},
			}, symbol, decimals, liffURL,
				i18n.T(lang, "budget_warning_over", "Shopping", 129.0, symbol, "387", symbol, "300"))},
			{"report", buildMonthlyReportFlex(lang, 2026, 12, 64000, 6194, 57806, []CategoryBreakdown{
				{Name: "Food", Amount: 3655, Percent: 59},
				{Name: "Shopping", Amount: 1290, Percent: 20.8},
				{Name: "Bills", Amount: 599, Percent: 9.7},
				{Name: "Transport", Amount: 500, Percent: 8.1},
				{Name: "Health", Amount: 150, Percent: 2.4},
			}, symbol, decimals, liffURL)},
			{"report-empty", buildMonthlyReportFlex(lang, 2026, 12, 0, 0, 0, nil, symbol, decimals, liffURL)},
			{"receipt-confirm-qr", buildReceiptConfirmationFlex(lang, &ReceiptDraft{
				ID: "preview-qr", Amount: 320, Date: "2026-12-06", Note: "FamilyMart",
				CategoryName: "food", Source: receipt.SourceTaiwanQR, InvoiceNumber: "XY98765432",
			}, symbol, decimals)},
			{"receipt-confirm-ai", buildReceiptConfirmationFlex(lang, &ReceiptDraft{
				ID: "preview-ai", Amount: 320, Date: "2026-12-02", Note: "Uber Ride",
				CategoryName: "transport", Source: receipt.SourceGeminiOCR, InvoiceNumber: "AB12345678",
				DuplicateOfDate: "2026-11-28",
			}, symbol, decimals)},
			{"debt-lent", buildDebtConfirmationFlex(lang, &dto.DebtItem{
				ID: testutil.UUID(1), Direction: model.DebtDirectionLent, Counterparty: "Rezhao",
				Amount: 500, Date: "2026-12-10", Note: "Dinner",
			}, symbol, decimals, liffURL)},
			{"debt-borrowed", buildDebtConfirmationFlex(lang, &dto.DebtItem{
				ID: testutil.UUID(2), Direction: model.DebtDirectionBorrowed, Counterparty: "Alice",
				Amount: 1200, Date: "2026-12-08",
			}, symbol, decimals, liffURL)},
			{"note-saved", buildNoteSavedMessage(lang, &dto.NoteItem{
				ID: testNoteID, Body: "call the landlord about the deposit\nask about the 15th",
				Tags: []string{"home", "rent", "todo", "urgent"},
			}, liffURL)},
			{"note-list", buildNoteListMessage(lang, NoteListCommand{}, &dto.NoteListResponse{
				Notes: []dto.NoteItem{
					{ID: testNoteID, Body: "passport renewal opens on the 15th", Pinned: true},
					{ID: testNoteID, Body: "catatan beli hadiah ultah mama, dan kado untuk Joel minggu depan yang sangat panjang sekali"},
					{ID: testNoteID, Body: "call the landlord about the deposit\nsecond line"},
				},
			}, liffURL)},
			{"debt-summary", buildDebtSummaryFlex(lang, &dto.DebtListResponse{
				CurrencySymbol: symbol, CurrencyDecimals: decimals,
				TotalOwedToYou: 1700, TotalYouOwe: 1200, NetBalance: 500,
				People: []dto.DebtPersonSummary{
					{Counterparty: "Rezhao", Net: 500},
					{Counterparty: "Alice", Net: -1200},
					{Counterparty: "Bob", Net: 1200},
				},
			}, liffURL)},
		}

		for _, card := range cards {
			fm, ok := card.msg.(*messaging_api.FlexMessage)
			if !ok {
				t.Fatalf("%s: expected *messaging_api.FlexMessage, got %T", card.name, card.msg)
			}
			raw, err := json.MarshalIndent(fm.Contents, "", "  ")
			if err != nil {
				t.Fatalf("%s: marshal bubble: %v", card.name, err)
			}
			path := filepath.Join(out, card.name+".json")
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
		}
	}
}
