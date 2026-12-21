package bot

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestBuildReceiptConfirmationFlex_QRAndAI(t *testing.T) {
	qrDraft := &ReceiptDraft{
		ID:            "draft-qr-001",
		UserID:        testutil.UUID(10),
		Amount:        245,
		Date:          "2026-12-01",
		Note:          "7-ELEVEN - Coffee, Sandwich",
		CategoryID:    testutil.UUID(5),
		CategoryName:  "food",
		Source:        receipt.SourceTaiwanQR,
		InvoiceNumber: "AB12345678",
	}

	msg := buildReceiptConfirmationFlex("en", qrDraft, "NT$", 0)
	flexMsg, ok := msg.(*messaging_api.FlexMessage)
	if !ok {
		t.Fatalf("expected *messaging_api.FlexMessage, got %T", msg)
	}
	raw, err := json.Marshal(flexMsg)
	if err != nil {
		t.Fatalf("marshal flex message: %v", err)
	}
	jsonStr := strings.ReplaceAll(string(raw), `\u0026`, "&")

	for _, want := range []string{
		i18n.T("en", "receipt_source_qr"),
		flexToneSuccess.bg,
		flexToneSuccess.text,
		i18n.T("en", "receipt_confirm_title"),
		"NT$245",
		"2026-12-01",
		"Food",
		"7-ELEVEN - Coffee, Sandwich",
		"AB12345678",
		i18n.T("en", "receipt_confirm_btn"),
		i18n.T("en", "receipt_change_cat_btn"),
		i18n.T("en", "receipt_cancel_btn"),
	} {
		if !strings.Contains(jsonStr, want) {
			t.Errorf("QR flex JSON missing %q:\n%s", want, jsonStr)
		}
	}
	if strings.Contains(jsonStr, flexToneError.bg) {
		t.Errorf("non-duplicate QR flex should not render duplicate warning box")
	}

	aiDraft := &ReceiptDraft{
		ID:           "draft-ai-002",
		UserID:       testutil.UUID(10),
		Amount:       18.50,
		Date:         "2026-12-02",
		Note:         "Uber Ride",
		CategoryID:   testutil.UUID(6),
		CategoryName: "transport",
		Source:       receipt.SourceGeminiOCR,
	}

	aiMsg := buildReceiptConfirmationFlex("zh-TW", aiDraft, "$", 2)
	aiRaw, err := json.Marshal(aiMsg)
	if err != nil {
		t.Fatalf("marshal AI flex message: %v", err)
	}
	aiJSON := string(aiRaw)

	for _, want := range []string{
		i18n.T("zh-TW", "receipt_source_ai"),
		flexToneInfo.bg,
		flexToneInfo.text,
		i18n.T("zh-TW", "receipt_confirm_title"),
		"$18.50",
		"2026-12-02",
		"交通",
		"Uber Ride",
	} {
		if !strings.Contains(aiJSON, want) {
			t.Errorf("AI flex JSON missing %q:\n%s", want, aiJSON)
		}
	}
	if strings.Contains(aiJSON, "發票號碼") {
		t.Errorf("AI flex without invoice number should omit invoice row")
	}
}

func TestBuildReceiptConfirmationFlex_DuplicateWarningBanner(t *testing.T) {
	for _, lang := range []string{"en", "zh-TW", "id"} {
		draft := &ReceiptDraft{
			ID:              "draft-dup-001",
			UserID:          testutil.UUID(42),
			Amount:          320,
			Date:            "2026-12-06",
			Note:            "FamilyMart",
			CategoryID:      testutil.UUID(5),
			CategoryName:    "food",
			Source:          receipt.SourceTaiwanQR,
			InvoiceNumber:   "XY98765432",
			DuplicateOfDate: "2026-11-28",
		}

		msg := buildReceiptConfirmationFlex(lang, draft, "NT$", 0)
		raw, err := json.Marshal(msg)
		if err != nil {
			t.Fatalf("[%s] marshal flex: %v", lang, err)
		}
		jsonStr := string(raw)
		wantWarn := i18n.T(lang, "receipt_duplicate_warn", "XY98765432", "2026-11-28")
		if !strings.Contains(jsonStr, wantWarn) {
			t.Errorf("[%s] flex JSON missing duplicate warning %q:\n%s", lang, wantWarn, jsonStr)
		}
		if !strings.Contains(jsonStr, flexToneError.bg) || !strings.Contains(jsonStr, flexToneError.text) {
			t.Errorf("[%s] flex JSON missing warning banner colors:\n%s", lang, jsonStr)
		}
	}
}

func TestReceiptPostbackSerialization(t *testing.T) {
	draft := &ReceiptDraft{
		ID:           "draft-pb-999",
		UserID:       testutil.UUID(7),
		Amount:       99.95,
		Date:         "2026-12-05",
		Note:         "Bookstore",
		CategoryID:   testutil.UUID(8),
		CategoryName: "shopping",
		Source:       receipt.SourceGeminiOCR,
	}

	msg := buildReceiptConfirmationFlex("en", draft, "$", 2)
	flexMsg := msg.(*messaging_api.FlexMessage)
	bubble := flexMsg.Contents.(*messaging_api.FlexBubble)
	// Footer: full-width Confirm, then a row holding Change category and Cancel.
	if bubble.Footer == nil || len(bubble.Footer.Contents) != 2 {
		t.Fatalf("expected confirm button plus a button row, got %+v", bubble.Footer)
	}
	buttonRow, ok := bubble.Footer.Contents[1].(*messaging_api.FlexBox)
	if !ok || len(buttonRow.Contents) != 2 {
		t.Fatalf("expected footer[1] to be a row of 2 buttons, got %+v", bubble.Footer.Contents[1])
	}
	buttons := []messaging_api.FlexComponentInterface{
		bubble.Footer.Contents[0],
		buttonRow.Contents[0],
		buttonRow.Contents[1],
	}

	wantActions := []string{"receipt_confirm", "receipt_change_cat", "receipt_cancel"}
	for i, comp := range buttons {
		btn, ok := comp.(*messaging_api.FlexButton)
		if !ok {
			t.Fatalf("footer[%d] expected *FlexButton, got %T", i, comp)
		}
		pa, ok := btn.Action.(*messaging_api.PostbackAction)
		if !ok {
			t.Fatalf("footer[%d] action expected *PostbackAction, got %T", i, btn.Action)
		}
		if len(pa.Data) > 300 {
			t.Errorf("postback data exceeds 300 bytes: %d", len(pa.Data))
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(pa.Data), &payload); err != nil {
			t.Fatalf("unmarshal postback data %q: %v", pa.Data, err)
		}
		if payload["action"] != wantActions[i] {
			t.Errorf("footer[%d] action = %v, want %q", i, payload["action"], wantActions[i])
		}
		if payload["draft_id"] != draft.ID {
			t.Errorf("footer[%d] draft_id = %v, want %q", i, payload["draft_id"], draft.ID)
		}
	}

	cats := make([]model.Category, 0, 15)
	for i := 1; i <= 15; i++ {
		cats = append(cats, model.Category{
			ID:   testutil.UUID(i),
			Type: model.TypeExpense,
			Name: "food",
		})
	}
	qrMsg := buildReceiptCategoryQuickReply("zh-TW", draft.ID, cats)
	textMsg, ok := qrMsg.(*messaging_api.TextMessage)
	if !ok {
		t.Fatalf("expected *messaging_api.TextMessage, got %T", qrMsg)
	}
	if textMsg.Text != i18n.T("zh-TW", "receipt_pick_category") {
		t.Errorf("quick reply text = %q, want %q", textMsg.Text, i18n.T("zh-TW", "receipt_pick_category"))
	}
	if textMsg.QuickReply == nil || len(textMsg.QuickReply.Items) != 13 {
		t.Fatalf("expected 13 quick reply items (LINE cap), got %+v", textMsg.QuickReply)
	}
	for i, item := range textMsg.QuickReply.Items {
		pa, ok := item.Action.(*messaging_api.PostbackAction)
		if !ok {
			t.Fatalf("quick reply item[%d] expected *PostbackAction, got %T", i, item.Action)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(pa.Data), &payload); err != nil {
			t.Fatalf("unmarshal quick reply postback %q: %v", pa.Data, err)
		}
		if payload["action"] != "receipt_set_cat" {
			t.Errorf("item[%d] action = %v, want receipt_set_cat", i, payload["action"])
		}
		if payload["draft_id"] != draft.ID {
			t.Errorf("item[%d] draft_id = %v, want %q", i, payload["draft_id"], draft.ID)
		}
		if payload["category_id"] != cats[i].ID.String() {
			t.Errorf("item[%d] category_id = %v, want %s", i, payload["category_id"], cats[i].ID)
		}
	}
}

func TestReceiptDraftLifecycleAndIDOR(t *testing.T) {
	ctx := context.Background()
	svc := NewService(nil, nil, nil, nil, nil, nil)

	ownerID := testutil.UUID(101)
	otherUserID := testutil.UUID(202)

	draft := ReceiptDraft{
		ID:            "draft-idor-001",
		UserID:        ownerID,
		Amount:        150,
		Date:          "2026-12-06",
		Note:          "Lunch",
		CategoryID:    testutil.UUID(5),
		CategoryName:  "food",
		Source:        receipt.SourceTaiwanQR,
		InvoiceNumber: "CD11223344",
		CreatedAt:     time.Now().UTC(),
	}
	if err := svc.saveReceiptDraft(ctx, draft); err != nil {
		t.Fatalf("saveReceiptDraft: %v", err)
	}

	// Cross-user read must be rejected
	if loaded, ok, err := svc.loadReceiptDraft(ctx, draft.ID, otherUserID); err != nil || ok || loaded != nil {
		t.Fatalf("expected IDOR read rejection, got loaded=%+v ok=%v err=%v", loaded, ok, err)
	}

	// Cross-user delete must be rejected and leave owner's draft intact
	if err := svc.deleteReceiptDraft(ctx, draft.ID, otherUserID); err != nil {
		t.Fatalf("deleteReceiptDraft (other user): %v", err)
	}
	loaded, ok, err := svc.loadReceiptDraft(ctx, draft.ID, ownerID)
	if err != nil || !ok || loaded == nil {
		t.Fatalf("owner draft should remain intact after cross-user delete attempt, got ok=%v err=%v", ok, err)
	}
	if loaded.Amount != 150 || loaded.InvoiceNumber != "CD11223344" {
		t.Errorf("unexpected loaded draft: %+v", loaded)
	}

	// Owner delete succeeds
	if err := svc.deleteReceiptDraft(ctx, draft.ID, ownerID); err != nil {
		t.Fatalf("deleteReceiptDraft (owner): %v", err)
	}
	if _, ok, err := svc.loadReceiptDraft(ctx, draft.ID, ownerID); err != nil || ok {
		t.Fatalf("expected deleted draft to be gone, got ok=%v err=%v", ok, err)
	}

	// Expired draft in fallback map is evicted on load
	expiredDraft := ReceiptDraft{
		ID:        "draft-expired-001",
		UserID:    ownerID,
		Amount:    50,
		Date:      "2026-12-06",
		CreatedAt: time.Now().UTC().Add(-(receiptDraftTTL + time.Minute)),
	}
	if err := svc.saveReceiptDraft(ctx, expiredDraft); err != nil {
		t.Fatalf("save expired draft: %v", err)
	}
	if _, ok, err := svc.loadReceiptDraft(ctx, expiredDraft.ID, ownerID); err != nil || ok {
		t.Fatalf("expected expired draft rejection, got ok=%v err=%v", ok, err)
	}

	// consumeReceiptDraft enforces ownership and prevents double-consumption
	consumeDraft := ReceiptDraft{
		ID:        "draft-consume-001",
		UserID:    ownerID,
		Amount:    210,
		Date:      "2026-12-06",
		CreatedAt: time.Now().UTC(),
	}
	if err := svc.saveReceiptDraft(ctx, consumeDraft); err != nil {
		t.Fatalf("save consume draft: %v", err)
	}
	if got, ok, err := svc.consumeReceiptDraft(ctx, consumeDraft.ID, otherUserID); err != nil || ok || got != nil {
		t.Fatalf("expected cross-user consume rejection, got %+v ok=%v err=%v", got, ok, err)
	}
	got, ok, err := svc.consumeReceiptDraft(ctx, consumeDraft.ID, ownerID)
	if err != nil || !ok || got == nil || got.Amount != 210 {
		t.Fatalf("expected first consume to succeed, got %+v ok=%v err=%v", got, ok, err)
	}
	if got2, ok2, err2 := svc.consumeReceiptDraft(ctx, consumeDraft.ID, ownerID); err2 != nil || ok2 || got2 != nil {
		t.Fatalf("expected second consume to fail (double-tap protection), got %+v ok=%v err=%v", got2, ok2, err2)
	}
}

func TestReceiptCategoryMatchingFallback(t *testing.T) {
	expenseCats := []model.Category{
		{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food"},
		{ID: testutil.UUID(2), Type: model.TypeExpense, Name: "transport"},
		{ID: testutil.UUID(3), Type: model.TypeExpense, Name: "other expense"},
	}

	expType := model.TypeExpense
	matched := MatchBestCategory(&QuickEntry{
		ExplicitType:      &expType,
		HasCurrencySymbol: true,
		CandidateKeywords: buildReceiptMatchCandidates("food", "latte", "Cafe"),
		Amount:            120,
		Note:              "Cafe - latte",
	}, expenseCats)
	if matched == nil || matched.Name != "food" {
		t.Fatalf("expected food match, got %+v", matched)
	}

	fallback := MatchBestCategory(&QuickEntry{
		ExplicitType:      &expType,
		HasCurrencySymbol: true,
		CandidateKeywords: buildReceiptMatchCandidates("", "mystery item", "Unknown Store"),
		Amount:            99,
		Note:              "Unknown Store - mystery item",
	}, expenseCats)
	if fallback == nil || fallback.Name != "other expense" {
		t.Fatalf("expected other expense fallback, got %+v", fallback)
	}
}

func TestConsumeReceiptDraftConcurrent(t *testing.T) {
	ctx := context.Background()
	svc := NewService(nil, nil, nil, nil, nil, nil)

	ownerID := testutil.UUID(777)
	draft := ReceiptDraft{
		ID:        "draft-concurrent-001",
		UserID:    ownerID,
		Amount:    320,
		Date:      "2026-12-07",
		Note:      "Dinner",
		CreatedAt: time.Now().UTC(),
	}
	if err := svc.saveReceiptDraft(ctx, draft); err != nil {
		t.Fatalf("saveReceiptDraft: %v", err)
	}

	const workers = 10
	var wg sync.WaitGroup
	var successes atomic.Int32
	var errs atomic.Int32
	start := make(chan struct{})

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start
			got, ok, err := svc.consumeReceiptDraft(ctx, draft.ID, ownerID)
			if err != nil {
				errs.Add(1)
				return
			}
			if ok && got != nil {
				successes.Add(1)
			}
		}()
	}

	close(start)
	wg.Wait()

	if errs.Load() != 0 {
		t.Fatalf("expected 0 errors, got %d", errs.Load())
	}
	if successes.Load() != 1 {
		t.Fatalf("expected exactly 1 successful consume, got %d", successes.Load())
	}
}

func TestServiceEnqueueEventsAndShutdown(t *testing.T) {
	svc := NewService(nil, nil, nil, nil, nil, nil)

	if !svc.EnqueueEvents(nil) {
		t.Fatalf("expected empty event slice to return true before shutdown")
	}
	if !svc.EnqueueEvents([]webhook.EventInterface{webhook.UnfollowEvent{}}) {
		t.Fatalf("expected EnqueueEvents to accept event batch before shutdown")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	if svc.EnqueueEvents([]webhook.EventInterface{webhook.UnfollowEvent{}}) {
		t.Fatalf("expected EnqueueEvents to reject batch after Shutdown")
	}
	if svc.EnqueueEvents(nil) {
		t.Fatalf("expected EnqueueEvents to reject even empty batch after Shutdown")
	}
}
