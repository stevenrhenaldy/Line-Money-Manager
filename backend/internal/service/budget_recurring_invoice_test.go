package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type fakeBudgetRepo struct {
	budgets      []model.Budget
	listErr      error
	upserted     *model.Budget
	upsertErr    error
	deletedID    uuid.UUID
	deleteErr    error
	lastUserID   uuid.UUID
	lastCatID    *uuid.UUID
	lastAmount   float64
	lastLedgerID uuid.UUID
}

func (f *fakeBudgetRepo) ListByLedger(_ context.Context, userID, ledgerID uuid.UUID) ([]model.Budget, error) {
	f.lastUserID = userID
	f.lastLedgerID = ledgerID
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.budgets, nil
}

func (f *fakeBudgetRepo) Upsert(_ context.Context, userID, ledgerID uuid.UUID, categoryID *uuid.UUID, amount float64) (*model.Budget, error) {
	f.lastUserID = userID
	f.lastLedgerID = ledgerID
	f.lastCatID = categoryID
	f.lastAmount = amount
	if f.upsertErr != nil {
		return nil, f.upsertErr
	}
	if f.upserted != nil {
		return f.upserted, nil
	}
	return &model.Budget{
		ID:         testutil.UUID(1),
		UserID:     userID,
		LedgerID:   ledgerID,
		CategoryID: categoryID,
		Amount:     amount,
	}, nil
}

func (f *fakeBudgetRepo) DeleteOwned(_ context.Context, userID, id uuid.UUID) error {
	f.lastUserID = userID
	f.deletedID = id
	return f.deleteErr
}

type fakeBudgetTxRepo struct {
	txs         []model.Transaction
	err         error
	calledYear  int
	calledMonth int
}

func (f *fakeBudgetTxRepo) ListCompletedByMonth(_ context.Context, _, _ uuid.UUID, year, month int) ([]model.Transaction, error) {
	f.calledYear = year
	f.calledMonth = month
	if f.err != nil {
		return nil, f.err
	}
	return f.txs, nil
}

type fakeCategoryFinder struct {
	cats map[uuid.UUID]*model.Category
	err  error
}

func (f *fakeCategoryFinder) FindCategoryByID(_ context.Context, id uuid.UUID) (*model.Category, error) {
	if f.err != nil {
		return nil, f.err
	}
	c, ok := f.cats[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return c, nil
}

type fakeRecurringRepo struct {
	items          []model.RecurringTransaction
	count          int64
	countErr       error
	due            []model.RecurringTransaction
	listErr        error
	createErr      error
	dueErr         error
	updateErr      error
	created        *model.RecurringTransaction
	updatedNextRun map[uuid.UUID]time.Time
	asOfDate       time.Time
}

func (f *fakeRecurringRepo) ListByLedger(_ context.Context, _, _ uuid.UUID) ([]model.RecurringTransaction, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.items, nil
}

func (f *fakeRecurringRepo) CountByUser(_ context.Context, _ uuid.UUID) (int64, error) {
	if f.countErr != nil {
		return 0, f.countErr
	}
	return f.count, nil
}

func (f *fakeRecurringRepo) Create(_ context.Context, item *model.RecurringTransaction) error {
	if f.createErr != nil {
		return f.createErr
	}
	item.ID = testutil.UUID(101)
	f.created = item
	return nil
}

func (f *fakeRecurringRepo) SetActiveOwned(_ context.Context, _, _ uuid.UUID, _ bool) error {
	return nil
}
func (f *fakeRecurringRepo) DeleteOwned(_ context.Context, _, _ uuid.UUID) error { return nil }

func (f *fakeRecurringRepo) ListDue(_ context.Context, asOfDate time.Time) ([]model.RecurringTransaction, error) {
	f.asOfDate = asOfDate
	if f.dueErr != nil {
		return nil, f.dueErr
	}
	return f.due, nil
}

func (f *fakeRecurringRepo) UpdateNextRunDate(_ context.Context, id uuid.UUID, nextDate time.Time) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	if f.updatedNextRun == nil {
		f.updatedNextRun = make(map[uuid.UUID]time.Time)
	}
	f.updatedNextRun[id] = nextDate
	return nil
}

type fakeRecurringTxRepo struct {
	created   []*model.Transaction
	failForID uuid.UUID
}

func (f *fakeRecurringTxRepo) Create(_ context.Context, tx *model.Transaction) error {
	if f.failForID != testutil.UUID(0) && tx.UserID == f.failForID {
		return errors.New("db insert failed")
	}
	tx.ID = testutil.UUID(len(f.created) + 1)
	f.created = append(f.created, tx)
	return nil
}

func (f *fakeRecurringTxRepo) FindByID(_ context.Context, id uuid.UUID) (*model.Transaction, error) {
	for _, tx := range f.created {
		if tx.ID == id {
			return tx, nil
		}
	}
	return nil, errors.New("not found")
}

type fakeInvoiceTxRepo struct {
	txs      []model.Transaction
	err      error
	gotStart time.Time
	gotEnd   time.Time
}

func (f *fakeInvoiceTxRepo) ListInvoicesByDateRange(_ context.Context, _, _ uuid.UUID, start, end time.Time) ([]model.Transaction, error) {
	f.gotStart = start
	f.gotEnd = end
	if f.err != nil {
		return nil, f.err
	}
	return f.txs, nil
}

func newTestUser(lang, symbol string, decimals int16, tz string) *model.User {
	return &model.User{
		ID:       testutil.UUID(7),
		Timezone: tz,
		Language: &model.Language{Code: lang},
		Currency: &model.Currency{Symbol: symbol, Decimals: decimals},
	}
}

func TestBudgetService_GetStatusThresholdsAndDefaults(t *testing.T) {
	foodID := testutil.UUID(1)
	transportID := testutil.UUID(2)
	billsID := testutil.UUID(3)

	budgetRepo := &fakeBudgetRepo{
		budgets: []model.Budget{
			{ID: testutil.UUID(10), UserID: testutil.UUID(7), CategoryID: nil, Amount: 1000},
			{ID: testutil.UUID(11), UserID: testutil.UUID(7), CategoryID: &foodID, Category: &model.Category{ID: foodID, Name: "food"}, Amount: 500},
			{ID: testutil.UUID(12), UserID: testutil.UUID(7), CategoryID: &transportID, Category: &model.Category{ID: transportID, Name: "transport"}, Amount: 200},
			{ID: testutil.UUID(13), UserID: testutil.UUID(7), CategoryID: &billsID, Category: &model.Category{ID: billsID, Name: "bills"}, Amount: 300},
		},
	}
	txRepo := &fakeBudgetTxRepo{
		txs: []model.Transaction{
			{Type: model.TypeIncome, Amount: 5000},                           // ignored
			{Type: model.TypeExpense, CategoryID: &foodID, Amount: 400},      // 80% -> warning
			{Type: model.TypeExpense, CategoryID: &transportID, Amount: 250}, // 125% -> exceeded
			{Type: model.TypeExpense, CategoryID: &billsID, Amount: 150},     // 50% -> ok
		},
	}
	userRepo := &fakeUserRepo{user: newTestUser("en", "NT$", 0, "Asia/Taipei")}

	svc := newBudgetServiceWithDeps(budgetRepo, txRepo, userRepo, nil)
	status, err := svc.GetStatus(context.Background(), testutil.UUID(7), 0, 0)
	if err != nil {
		t.Fatalf("GetStatus failed: %v", err)
	}

	now := userRepo.user.Now()
	if status.Year != now.Year() || status.Month != int(now.Month()) {
		t.Fatalf("expected default %d-%02d, got %d-%02d", now.Year(), now.Month(), status.Year, status.Month)
	}
	if status.Overall == nil {
		t.Fatal("expected overall budget")
	}
	// Total expense = 400 + 250 + 150 = 800 / 1000 = 80% -> warning
	assertFloatNear(t, "overall.spent", status.Overall.Spent, 800)
	assertFloatNear(t, "overall.remaining", status.Overall.Remaining, 200)
	assertFloatNear(t, "overall.percent", status.Overall.Percent, 80)
	if status.Overall.Status != BudgetStatusWarning {
		t.Fatalf("overall status = %q, want %q", status.Overall.Status, BudgetStatusWarning)
	}

	if len(status.Categories) != 3 {
		t.Fatalf("expected 3 category budgets, got %d", len(status.Categories))
	}
	if status.Categories[0].Status != BudgetStatusWarning {
		t.Fatalf("food status = %q, want warning", status.Categories[0].Status)
	}
	if status.Categories[1].Status != BudgetStatusExceeded {
		t.Fatalf("transport status = %q, want exceeded", status.Categories[1].Status)
	}
	assertFloatNear(t, "transport.remaining", status.Categories[1].Remaining, -50)
	if status.Categories[2].Status != BudgetStatusOK {
		t.Fatalf("bills status = %q, want ok", status.Categories[2].Status)
	}
}

func TestBudgetService_UpsertValidation(t *testing.T) {
	incomeCatID := testutil.UUID(10)
	otherUserID := testutil.UUID(99)
	foreignCatID := testutil.UUID(11)
	expenseCatID := testutil.UUID(12)

	catFinder := &fakeCategoryFinder{
		cats: map[uuid.UUID]*model.Category{
			incomeCatID:  {ID: incomeCatID, Type: model.TypeIncome, Name: "salary"},
			foreignCatID: {ID: foreignCatID, UserID: &otherUserID, Type: model.TypeExpense, Name: "private"},
			expenseCatID: {ID: expenseCatID, Type: model.TypeExpense, Name: "food"},
		},
	}
	budgetRepo := &fakeBudgetRepo{}
	user := newTestUser("en", "NT$", 0, "UTC")
	user.ActiveLedgerID = ptrUUID(testutil.UUID(42))
	svc := newBudgetServiceWithDeps(budgetRepo, nil, &fakeUserRepo{user: user}, catFinder)

	if _, err := svc.Upsert(context.Background(), testutil.UUID(7), dto.UpsertBudgetRequest{CategoryID: &incomeCatID, Amount: 500}); !errors.Is(err, ErrInvalidBudgetCategory) {
		t.Fatalf("expected ErrInvalidBudgetCategory for income category, got %v", err)
	}
	if _, err := svc.Upsert(context.Background(), testutil.UUID(7), dto.UpsertBudgetRequest{CategoryID: &foreignCatID, Amount: 500}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for foreign category, got %v", err)
	}
	if _, err := svc.Upsert(context.Background(), testutil.UUID(7), dto.UpsertBudgetRequest{CategoryID: &expenseCatID, Amount: 1234.567}); err != nil {
		t.Fatalf("expected valid expense category upsert to succeed, got %v", err)
	}
	assertFloatNear(t, "upserted amount", budgetRepo.lastAmount, 1234.57)
	if budgetRepo.lastLedgerID != testutil.UUID(42) {
		t.Fatalf("budget saved to ledger %d, want the active ledger 42", budgetRepo.lastLedgerID)
	}
}

func TestBudgetService_CheckExpenseBudgetWarning(t *testing.T) {
	foodID := testutil.UUID(1)
	otherID := testutil.UUID(2)
	txDate := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		budgets    []model.Budget
		txs        []model.Transaction
		catID      *uuid.UUID
		lang       string
		wantSubstr string
		wantEmpty  bool
	}{
		{
			name: "below threshold returns empty",
			budgets: []model.Budget{
				{ID: testutil.UUID(1), UserID: testutil.UUID(7), Amount: 1000},
				{ID: testutil.UUID(2), UserID: testutil.UUID(7), CategoryID: &foodID, Category: &model.Category{ID: foodID, Name: "food"}, Amount: 500},
			},
			txs: []model.Transaction{
				{Type: model.TypeExpense, CategoryID: &foodID, Amount: 300},
			},
			catID:     &foodID,
			lang:      "en",
			wantEmpty: true,
		},
		{
			name: "category near threshold triggers budget_warning_near",
			budgets: []model.Budget{
				{ID: testutil.UUID(1), UserID: testutil.UUID(7), Amount: 5000},
				{ID: testutil.UUID(2), UserID: testutil.UUID(7), CategoryID: &foodID, Category: &model.Category{ID: foodID, Name: "food"}, Amount: 500},
			},
			txs: []model.Transaction{
				{Type: model.TypeExpense, CategoryID: &foodID, Amount: 425},
			},
			catID:      &foodID,
			lang:       "en",
			wantSubstr: "Food is at 85% (NT$425 / NT$500)",
		},
		{
			name: "category exceeded triggers budget_warning_over",
			budgets: []model.Budget{
				{ID: testutil.UUID(2), UserID: testutil.UUID(7), CategoryID: &foodID, Category: &model.Category{ID: foodID, Name: "food"}, Amount: 500},
			},
			txs: []model.Transaction{
				{Type: model.TypeExpense, CategoryID: &foodID, Amount: 600},
			},
			catID:      &foodID,
			lang:       "zh-TW",
			wantSubstr: "餐飲 已達 120%（NT$600 / NT$500）",
		},
		{
			name: "falls back to overall budget when category below 80%",
			budgets: []model.Budget{
				{ID: testutil.UUID(1), UserID: testutil.UUID(7), Amount: 1000},
				{ID: testutil.UUID(2), UserID: testutil.UUID(7), CategoryID: &foodID, Category: &model.Category{ID: foodID, Name: "food"}, Amount: 500},
			},
			txs: []model.Transaction{
				{Type: model.TypeExpense, CategoryID: &foodID, Amount: 100},
				{Type: model.TypeExpense, CategoryID: &otherID, Amount: 950},
			},
			catID:      &foodID,
			lang:       "en",
			wantSubstr: "Overall reached 105% (NT$1,050 / NT$1,000)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := newBudgetServiceWithDeps(
				&fakeBudgetRepo{budgets: tc.budgets},
				&fakeBudgetTxRepo{txs: tc.txs},
				&fakeUserRepo{user: newTestUser(tc.lang, "NT$", 0, "UTC")},
				nil,
			)
			got := svc.CheckExpenseBudgetWarning(context.Background(), newTestUser(tc.lang, "NT$", 0, "UTC"), tc.catID, txDate, tc.lang)
			if tc.wantEmpty {
				if got != "" {
					t.Fatalf("expected empty warning, got %q", got)
				}
				return
			}
			if !strings.Contains(got, tc.wantSubstr) {
				t.Fatalf("warning = %q, want substring %q", got, tc.wantSubstr)
			}
		})
	}
}

func TestComputeNextRunDate(t *testing.T) {
	tests := []struct {
		name       string
		freq       string
		dayOfWeek  int
		dayOfMonth int
		after      time.Time
		want       string
	}{
		{
			name:      "weekly same weekday returns afterDate",
			freq:      "weekly",
			dayOfWeek: int(time.Wednesday),
			after:     time.Date(2026, 4, 8, 15, 30, 0, 0, time.UTC), // Wednesday
			want:      "2026-04-08",
		},
		{
			name:      "weekly wraps to next week",
			freq:      "weekly",
			dayOfWeek: int(time.Monday),
			after:     time.Date(2026, 4, 8, 0, 0, 0, 0, time.UTC), // Wednesday
			want:      "2026-04-13",
		},
		{
			name:       "monthly 31 clamps to Feb 28 in non-leap year",
			freq:       "monthly",
			dayOfMonth: 31,
			after:      time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			want:       "2026-02-28",
		},
		{
			name:       "monthly 31 clamps to Feb 29 in leap year",
			freq:       "monthly",
			dayOfMonth: 31,
			after:      time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
			want:       "2024-02-29",
		},
		{
			name:       "monthly 31 advances from Feb 28+1 to Mar 31",
			freq:       "monthly",
			dayOfMonth: 31,
			after:      time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1),
			want:       "2026-03-31",
		},
		{
			name:       "monthly 15 past in current month moves to next month",
			freq:       "monthly",
			dayOfMonth: 15,
			after:      time.Date(2026, 4, 16, 0, 0, 0, 0, time.UTC),
			want:       "2026-05-15",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeNextRunDate(tc.freq, tc.dayOfWeek, tc.dayOfMonth, tc.after).Format("2006-01-02")
			if got != tc.want {
				t.Fatalf("ComputeNextRunDate() = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestRecurringService_ProcessDue(t *testing.T) {
	recRepo := &fakeRecurringRepo{
		due: []model.RecurringTransaction{
			{
				ID:          testutil.UUID(1),
				UserID:      testutil.UUID(10),
				Type:        model.TypeExpense,
				CategoryID:  testutil.UUID(3),
				Category:    &model.Category{ID: testutil.UUID(3), Name: "bills"},
				Amount:      1200,
				Note:        "Rent",
				Frequency:   "monthly",
				DayOfMonth:  31,
				NextRunDate: time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
				Active:      true,
			},
			{
				ID:          testutil.UUID(2),
				UserID:      testutil.UUID(11), // simulated create failure
				Type:        model.TypeIncome,
				CategoryID:  testutil.UUID(1),
				Amount:      3000,
				Note:        "Retainer",
				Frequency:   "weekly",
				DayOfWeek:   int16(time.Monday),
				NextRunDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
				Active:      true,
			},
			{
				ID:          testutil.UUID(3),
				UserID:      testutil.UUID(12),
				Type:        model.TypeExpense,
				CategoryID:  testutil.UUID(4),
				Amount:      50,
				Note:        "Gym",
				Frequency:   "weekly",
				DayOfWeek:   int16(time.Monday),
				NextRunDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
				Active:      true,
			},
		},
	}
	txRepo := &fakeRecurringTxRepo{failForID: testutil.UUID(11)}
	svc := newRecurringServiceWithDeps(recRepo, txRepo, nil, nil)

	now := time.Date(2026, 3, 2, 14, 30, 0, 0, time.UTC)
	count, err := svc.ProcessDue(context.Background(), now)
	if err != nil {
		t.Fatalf("ProcessDue failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("processed = %d, want 2", count)
	}
	if recRepo.asOfDate.Format("2006-01-02") != "2026-03-02" {
		t.Fatalf("asOfDate = %s, want 2026-03-02", recRepo.asOfDate.Format("2006-01-02"))
	}
	if len(txRepo.created) != 2 {
		t.Fatalf("created txs = %d, want 2", len(txRepo.created))
	}
	if txRepo.created[0].Step != model.StepCompleteQuick {
		t.Fatalf("tx step = %d, want %d", txRepo.created[0].Step, model.StepCompleteQuick)
	}
	if txRepo.created[0].Date == nil || txRepo.created[0].Date.Format("2006-01-02") != "2026-02-28" {
		t.Fatalf("first tx date = %v, want 2026-02-28", txRepo.created[0].Date)
	}
	if got := recRepo.updatedNextRun[testutil.UUID(1)].Format("2006-01-02"); got != "2026-03-31" {
		t.Fatalf("rule 1 next_run_date = %s, want 2026-03-31", got)
	}
	if _, exists := recRepo.updatedNextRun[testutil.UUID(2)]; exists {
		t.Fatal("failed rule 2 must not advance next_run_date")
	}
	if got := recRepo.updatedNextRun[testutil.UUID(3)].Format("2006-01-02"); got != "2026-03-09" {
		t.Fatalf("rule 3 next_run_date = %s, want 2026-03-09", got)
	}
}

func TestRecurringService_ProcessDue_PerUserTimezone(t *testing.T) {
	// 2026-03-01T17:00:00Z = 2026-03-02T01:00:00+08:00 (Asia/Taipei) and 2026-03-01T12:00:00-05:00 (America/New_York)
	now := time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)
	recRepo := &fakeRecurringRepo{
		due: []model.RecurringTransaction{
			{
				ID:          testutil.UUID(1),
				UserID:      testutil.UUID(101),
				User:        &model.User{ID: testutil.UUID(101), Timezone: "Asia/Taipei"},
				Type:        model.TypeExpense,
				CategoryID:  testutil.UUID(3),
				Amount:      100,
				Note:        "Taipei Rent",
				Frequency:   "monthly",
				DayOfMonth:  2,
				NextRunDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
				Active:      true,
			},
			{
				ID:          testutil.UUID(2),
				UserID:      testutil.UUID(102),
				User:        &model.User{ID: testutil.UUID(102), Timezone: "America/New_York"},
				Type:        model.TypeExpense,
				CategoryID:  testutil.UUID(3),
				Amount:      200,
				Note:        "NY Rent",
				Frequency:   "monthly",
				DayOfMonth:  2,
				NextRunDate: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
				Active:      true,
			},
		},
	}
	txRepo := &fakeRecurringTxRepo{}
	svc := newRecurringServiceWithDeps(recRepo, txRepo, nil, nil)

	count, err := svc.ProcessDue(context.Background(), now)
	if err != nil {
		t.Fatalf("ProcessDue failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("processed = %d, want 1 (only Asia/Taipei rule should run)", count)
	}
	if len(txRepo.created) != 1 || txRepo.created[0].UserID != testutil.UUID(101) {
		t.Fatalf("expected only user 101 transaction, got %+v", txRepo.created)
	}
	if _, exists := recRepo.updatedNextRun[testutil.UUID(2)]; exists {
		t.Fatal("America/New_York rule must not run before its local date 2026-03-02")
	}
}

func TestInvoiceService_ListByPeriodAndCheckLotteryAllTiers(t *testing.T) {
	invPtr := func(s string) *string { return &s }
	date := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)

	txRepo := &fakeInvoiceTxRepo{
		txs: []model.Transaction{
			{ID: testutil.UUID(1), InvoiceNumber: invPtr("AA11111111"), Date: &date, Amount: 100, Note: "Special"},
			{ID: testutil.UUID(2), InvoiceNumber: invPtr("BB-22222222"), Date: &date, Amount: 100, Note: "Grand"},
			{ID: testutil.UUID(3), InvoiceNumber: invPtr("CC33333333"), Date: &date, Amount: 100, Note: "First"},
			{ID: testutil.UUID(4), InvoiceNumber: invPtr("DD93333333"), Date: &date, Amount: 100, Note: "Second"},
			{ID: testutil.UUID(5), InvoiceNumber: invPtr("EE99333333"), Date: &date, Amount: 100, Note: "Third"},
			{ID: testutil.UUID(6), InvoiceNumber: invPtr("FF99933333"), Date: &date, Amount: 100, Note: "Fourth"},
			{ID: testutil.UUID(7), InvoiceNumber: invPtr("GG99993333"), Date: &date, Amount: 100, Note: "Fifth"},
			{ID: testutil.UUID(8), InvoiceNumber: invPtr("HH99999333"), Date: &date, Amount: 100, Note: "Sixth"},
			{ID: testutil.UUID(9), InvoiceNumber: invPtr("JJ88888888"), Date: &date, Amount: 100, Note: "Miss"},
		},
	}
	user := newTestUser("zh-TW", "NT$", 0, "Asia/Taipei")
	user.Currency.Code = "TWD"
	userRepo := &fakeUserRepo{user: user}
	svc := newInvoiceServiceWithDeps(txRepo, userRepo)

	if _, err := svc.ListByPeriod(context.Background(), testutil.UUID(7), 2026, 2); !errors.Is(err, ErrInvalidInvoicePeriod) {
		t.Fatalf("expected ErrInvalidInvoicePeriod for even start_month, got %v", err)
	}

	listResp, err := svc.ListByPeriod(context.Background(), testutil.UUID(7), 2026, 3)
	if err != nil {
		t.Fatalf("ListByPeriod failed: %v", err)
	}
	if listResp.StartMonth != 3 || listResp.EndMonth != 4 || len(listResp.Invoices) != 9 {
		t.Fatalf("unexpected ListByPeriod response: %+v", listResp)
	}
	if txRepo.gotStart.Format("2006-01-02") != "2026-03-01" || txRepo.gotEnd.Format("2006-01-02") != "2026-05-01" {
		t.Fatalf("unexpected query date range: %s to %s", txRepo.gotStart, txRepo.gotEnd)
	}

	// Validation on invalid winning number
	if _, err := svc.CheckLottery(context.Background(), testutil.UUID(7), dto.CheckLotteryRequest{
		Year:         2026,
		StartMonth:   3,
		SpecialPrize: "1234",
	}); !errors.Is(err, ErrInvalidWinningNumber) {
		t.Fatalf("expected ErrInvalidWinningNumber, got %v", err)
	}

	checkResp, err := svc.CheckLottery(context.Background(), testutil.UUID(7), dto.CheckLotteryRequest{
		Year:         2026,
		StartMonth:   3,
		SpecialPrize: "11111111",
		GrandPrize:   "22222222",
		FirstPrizes:  []string{"33333333", "", "99999333"}, // also tests highest-tier selection if 2 first prizes match
	})
	if err != nil {
		t.Fatalf("CheckLottery failed: %v", err)
	}

	if checkResp.TotalChecked != 9 {
		t.Fatalf("TotalChecked = %d, want 9", checkResp.TotalChecked)
	}
	if len(checkResp.Winners) != 8 {
		t.Fatalf("Winners len = %d, want 8", len(checkResp.Winners))
	}

	wantTiers := map[uuid.UUID]struct {
		tier   string
		amount float64
	}{
		testutil.UUID(1): {"special_prize", 10000000},
		testutil.UUID(2): {"grand_prize", 2000000},
		testutil.UUID(3): {"first", 200000},
		testutil.UUID(4): {"second", 40000},
		testutil.UUID(5): {"third", 10000},
		testutil.UUID(6): {"fourth", 4000},
		testutil.UUID(7): {"fifth", 1000},
		testutil.UUID(8): {"first", 200000}, // matches "99999333" (first) AND "33333333" (sixth) -> highest tier wins!
		testutil.UUID(9): {"", 0},
	}

	for _, res := range checkResp.Results {
		want := wantTiers[res.ID]
		if res.PrizeTier != want.tier || res.PrizeAmount != want.amount {
			t.Fatalf("invoice %d (%s): got (%q, %v), want (%q, %v)",
				res.ID, res.InvoiceNumber, res.PrizeTier, res.PrizeAmount, want.tier, want.amount)
		}
	}

	expectedTotal := 10000000.0 + 2000000 + 200000 + 40000 + 10000 + 4000 + 1000 + 200000
	assertFloatNear(t, "TotalPrize", checkResp.TotalPrize, expectedTotal)

	// Verify sixth prize explicitly without an overlapping exact first prize
	sixthResp, err := svc.CheckLottery(context.Background(), testutil.UUID(7), dto.CheckLotteryRequest{
		Year:        2026,
		StartMonth:  3,
		FirstPrizes: []string{"33333333"},
	})
	if err != nil {
		t.Fatalf("CheckLottery sixth tier check failed: %v", err)
	}
	if sixthResp.Results[7].PrizeTier != "sixth" || sixthResp.Results[7].PrizeAmount != 200 {
		t.Fatalf("invoice 8 expected (sixth, 200), got (%q, %v)", sixthResp.Results[7].PrizeTier, sixthResp.Results[7].PrizeAmount)
	}
}

type fakeInvoiceDrawFinder struct {
	draw       *model.InvoiceDraw
	err        error
	calledYear int
	calledSM   int
}

func (f *fakeInvoiceDrawFinder) FindByPeriod(_ context.Context, year, startMonth int) (*model.InvoiceDraw, error) {
	f.calledYear = year
	f.calledSM = startMonth
	if f.err != nil {
		return nil, f.err
	}
	return f.draw, nil
}

func TestInvoiceService_CurrencyTWDGatingAndGetDraw(t *testing.T) {
	usdUser := newTestUser("en", "$", 2, "UTC")
	usdUser.Currency.Code = "USD"
	usdSvc := newInvoiceServiceWithDeps(&fakeInvoiceTxRepo{}, &fakeUserRepo{user: usdUser})

	if _, err := usdSvc.ListByPeriod(context.Background(), testutil.UUID(7), 2026, 3); !errors.Is(err, ErrCurrencyNotTWD) {
		t.Fatalf("ListByPeriod for USD user: got %v, want ErrCurrencyNotTWD", err)
	}
	if _, err := usdSvc.CheckLottery(context.Background(), testutil.UUID(7), dto.CheckLotteryRequest{Year: 2026, StartMonth: 3}); !errors.Is(err, ErrCurrencyNotTWD) {
		t.Fatalf("CheckLottery for USD user: got %v, want ErrCurrencyNotTWD", err)
	}
	if _, err := usdSvc.GetDraw(context.Background(), testutil.UUID(7), 2026, 3); !errors.Is(err, ErrCurrencyNotTWD) {
		t.Fatalf("GetDraw for USD user: got %v, want ErrCurrencyNotTWD", err)
	}

	twdUser := newTestUser("zh-TW", "NT$", 0, "Asia/Taipei")
	twdUser.Currency.Code = "TWD"
	twdSvc := newInvoiceServiceWithDeps(&fakeInvoiceTxRepo{}, &fakeUserRepo{user: twdUser})

	// nil drawFinder returns Draw: nil without error
	resp, err := twdSvc.GetDraw(context.Background(), testutil.UUID(7), 2026, 3)
	if err != nil {
		t.Fatalf("GetDraw with nil drawFinder failed: %v", err)
	}
	if resp == nil || resp.Draw != nil {
		t.Fatalf("expected nil Draw when drawFinder is nil, got %+v", resp)
	}

	// gorm.ErrRecordNotFound returns Draw: nil without error
	twdSvc.SetDrawFinder(&fakeInvoiceDrawFinder{err: gorm.ErrRecordNotFound})
	resp, err = twdSvc.GetDraw(context.Background(), testutil.UUID(7), 2026, 3)
	if err != nil {
		t.Fatalf("GetDraw with ErrRecordNotFound failed: %v", err)
	}
	if resp == nil || resp.Draw != nil {
		t.Fatalf("expected nil Draw when record not found, got %+v", resp)
	}

	// Populated draw unmarshals FirstPrizes and computes EndMonth = StartMonth + 1
	pub := time.Date(2026, 5, 25, 0, 0, 0, 0, time.UTC)
	finder := &fakeInvoiceDrawFinder{
		draw: &model.InvoiceDraw{
			Year:         2026,
			StartMonth:   3,
			SpecialPrize: "12345678",
			GrandPrize:   "87654321",
			FirstPrizes:  datatypes.JSON([]byte(`["11111111","22222222","33333333"]`)),
			PublishedAt:  &pub,
		},
	}
	twdSvc.SetDrawFinder(finder)
	resp, err = twdSvc.GetDraw(context.Background(), testutil.UUID(7), 2026, 3)
	if err != nil {
		t.Fatalf("GetDraw failed: %v", err)
	}
	if finder.calledYear != 2026 || finder.calledSM != 3 {
		t.Fatalf("FindByPeriod called with (%d, %d), want (2026, 3)", finder.calledYear, finder.calledSM)
	}
	if resp.Draw == nil {
		t.Fatal("expected non-nil Draw")
	}
	if resp.Draw.Year != 2026 || resp.Draw.StartMonth != 3 || resp.Draw.EndMonth != 4 {
		t.Fatalf("unexpected period in DrawDTO: %+v", resp.Draw)
	}
	if resp.Draw.SpecialPrize != "12345678" || resp.Draw.GrandPrize != "87654321" {
		t.Fatalf("unexpected prizes in DrawDTO: %+v", resp.Draw)
	}
	if len(resp.Draw.FirstPrizes) != 3 || resp.Draw.FirstPrizes[0] != "11111111" || resp.Draw.FirstPrizes[2] != "33333333" {
		t.Fatalf("unexpected FirstPrizes: %+v", resp.Draw.FirstPrizes)
	}
	if resp.Draw.PublishedAt == nil || !resp.Draw.PublishedAt.Equal(pub) {
		t.Fatalf("unexpected PublishedAt: %v", resp.Draw.PublishedAt)
	}
}

func TestRecurringService_CreateLimit(t *testing.T) {
	userID := testutil.UUID(20)
	catID := testutil.UUID(4)
	cats := &fakeCategoryFinder{cats: map[uuid.UUID]*model.Category{
		catID: {ID: catID, Type: model.TypeExpense, Name: "food"},
	}}
	users := &fakeUserRepo{user: &model.User{ID: userID}}
	req := dto.CreateRecurringRequest{
		Type:       model.TypeExpense,
		CategoryID: catID,
		Amount:     10,
		Note:       "rent",
		Frequency:  "monthly",
		DayOfMonth: 5,
	}

	below := &fakeRecurringRepo{count: MaxRecurringPerUser - 1}
	svc := newRecurringServiceWithDeps(below, &fakeRecurringTxRepo{}, users, cats)
	if _, err := svc.Create(context.Background(), userID, req); err != nil {
		t.Fatalf("create below limit failed: %v", err)
	}
	if below.created == nil {
		t.Fatal("expected recurring rule to be created below limit")
	}

	atLimit := &fakeRecurringRepo{count: MaxRecurringPerUser}
	svc = newRecurringServiceWithDeps(atLimit, &fakeRecurringTxRepo{}, users, cats)
	if _, err := svc.Create(context.Background(), userID, req); !errors.Is(err, ErrRecurringLimitReached) {
		t.Fatalf("expected ErrRecurringLimitReached at limit, got %v", err)
	}
	if atLimit.created != nil {
		t.Fatal("rule must not be created at limit")
	}
}
