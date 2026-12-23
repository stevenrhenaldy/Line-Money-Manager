package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/gorm"
)

type fakeTxRepo struct {
	monthlyItems   []model.Transaction
	monthlyErr     error
	aggRows        []repository.MonthlyAggregateRow
	aggErr         error
	catAggRows     []repository.CategoryAggregateRow
	catAggErr      error
	findByIDTx     *model.Transaction
	updatedFields  map[string]any
	calledYear     int
	calledMonth    int
	calledUserID   uuid.UUID
	calledLedgerID uuid.UUID
	prevStart      time.Time
	prevEnd        time.Time
	trailingStart  time.Time
	trailingEnd    time.Time
}

func (f *fakeTxRepo) Create(_ context.Context, _ *model.Transaction) error { return nil }
func (f *fakeTxRepo) FindByID(_ context.Context, _ uuid.UUID) (*model.Transaction, error) {
	if f.findByIDTx != nil {
		return f.findByIDTx, nil
	}
	return nil, nil
}
func (f *fakeTxRepo) ListCompletedByMonth(_ context.Context, userID, ledgerID uuid.UUID, year, month int) ([]model.Transaction, error) {
	f.calledUserID = userID
	f.calledLedgerID = ledgerID
	f.calledYear = year
	f.calledMonth = month
	if f.monthlyErr != nil {
		return nil, f.monthlyErr
	}
	return f.monthlyItems, nil
}
func (f *fakeTxRepo) UpdateFields(_ context.Context, _ uuid.UUID, fields map[string]any) error {
	f.updatedFields = fields
	return nil
}
func (f *fakeTxRepo) DeleteByID(_ context.Context, _ uuid.UUID) (int64, error) { return 0, nil }
func (f *fakeTxRepo) SearchCompleted(_ context.Context, _, _ uuid.UUID, _ string, _ *model.TransactionType, _ *uuid.UUID, _ int) ([]model.Transaction, error) {
	return nil, nil
}
func (f *fakeTxRepo) GetMonthlyAggregates(_ context.Context, _, _ uuid.UUID, start, end time.Time) ([]repository.MonthlyAggregateRow, error) {
	f.prevStart = start
	f.prevEnd = end
	if f.aggErr != nil {
		return nil, f.aggErr
	}
	return f.aggRows, nil
}
func (f *fakeTxRepo) GetCategoryExpenseAggregates(_ context.Context, _, _ uuid.UUID, start, end time.Time) ([]repository.CategoryAggregateRow, error) {
	f.trailingStart = start
	f.trailingEnd = end
	if f.catAggErr != nil {
		return nil, f.catAggErr
	}
	return f.catAggRows, nil
}

type fakeUserRepo struct {
	user *model.User
	err  error
}

func (f *fakeUserRepo) FindByID(_ context.Context, _ uuid.UUID) (*model.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.user, nil
}

func ptrUUID(v uuid.UUID) *uuid.UUID { return &v }
func ptrDate(y, m, d int) *time.Time {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return &t
}

func assertFloatNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func assertPtrFloatNear(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %v", name, want)
	}
	assertFloatNear(t, name, *got, want)
}

func TestGetAnalytics_PastMonthFullMetrics(t *testing.T) {
	user := &model.User{
		ID:       testutil.UUID(42),
		Timezone: "UTC",
		Currency: &model.Currency{Code: "TWD", Symbol: "NT$", Decimals: 0},
	}

	// 2024-02 is a leap year (29 days).
	// Feb 1 2024 = Thursday (4), Feb 2 = Friday (5), Feb 3 = Saturday (6), Feb 4 = Sunday (0).
	// In Feb 2024 (29 days): Thu=5, Fri=4, Sat=4, Sun=4, Mon=4, Tue=4, Wed=4 -> Mon-Fri = 21 days, Sat-Sun = 8 days.
	txs := []model.Transaction{
		{ID: testutil.UUID(1), UserID: testutil.UUID(42), Type: model.TypeIncome, CategoryID: ptrUUID(testutil.UUID(1)), Category: &model.Category{ID: testutil.UUID(1), Name: "salary"}, Amount: 1000, Date: ptrDate(2024, 2, 1), Note: "paycheck"},
		{ID: testutil.UUID(2), UserID: testutil.UUID(42), Type: model.TypeIncome, CategoryID: nil, Category: nil, Amount: 200, Date: ptrDate(2024, 2, 10), Note: "misc"},
		// Expenses across 7 categories (to verify top 6 cap on category_trends) and 6 expense items (to verify top 5 cap & sort on top_expenses)
		{ID: testutil.UUID(10), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(10)), Category: &model.Category{ID: testutil.UUID(10), Name: "rent"}, Amount: 300, Date: ptrDate(2024, 2, 1), Note: "feb rent"},
		{ID: testutil.UUID(11), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(11)), Category: &model.Category{ID: testutil.UUID(11), Name: "food"}, Amount: 150, Date: ptrDate(2024, 2, 3), Note: "dinner"},
		{ID: testutil.UUID(12), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(11)), Category: &model.Category{ID: testutil.UUID(11), Name: "food"}, Amount: 50, Date: ptrDate(2024, 2, 4), Note: "lunch"},
		{ID: testutil.UUID(13), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(12)), Category: &model.Category{ID: testutil.UUID(12), Name: "transport"}, Amount: 100, Date: ptrDate(2024, 2, 2), Note: "pass"},
		{ID: testutil.UUID(14), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(13)), Category: &model.Category{ID: testutil.UUID(13), Name: "shopping"}, Amount: 100, Date: ptrDate(2024, 2, 5), Note: "shoes"},
		{ID: testutil.UUID(15), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(14)), Category: &model.Category{ID: testutil.UUID(14), Name: "bills"}, Amount: 40, Date: ptrDate(2024, 2, 6), Note: "electric"},
		{ID: testutil.UUID(16), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: ptrUUID(testutil.UUID(15)), Category: &model.Category{ID: testutil.UUID(15), Name: "health"}, Amount: 20, Date: ptrDate(2024, 2, 7), Note: "pharmacy"},
		{ID: testutil.UUID(17), UserID: testutil.UUID(42), Type: model.TypeExpense, CategoryID: nil, Category: nil, Amount: 10, Date: ptrDate(2024, 2, 8), Note: "uncategorized"},
	}

	repo := &fakeTxRepo{
		monthlyItems: txs,
		aggRows: []repository.MonthlyAggregateRow{
			{Year: 2024, Month: 1, Type: model.TypeIncome, Total: 1000},
			{Year: 2024, Month: 1, Type: model.TypeExpense, Total: 500},
		},
		catAggRows: []repository.CategoryAggregateRow{
			{CategoryName: "rent", Total: 900},          // 3mo avg = 300 -> 0%
			{CategoryName: "food", Total: 450},          // 3mo avg = 150 -> +33.33%
			{CategoryName: "transport", Total: 600},     // 3mo avg = 200 -> -50%
			{CategoryName: "bills", Total: 120},         // 3mo avg = 40 -> 0%
			{CategoryName: "health", Total: 0},          // 3mo avg = 0 -> nil
			{CategoryName: "other expense", Total: 150}, // not in top 6 because shopping=100, bills=40, health=20
		},
	}

	svc := &TransactionService{
		txRepo:   repo,
		userRepo: &fakeUserRepo{user: user},
	}

	resp, err := svc.GetAnalytics(context.Background(), testutil.UUID(42), 2024, 2)
	if err != nil {
		t.Fatalf("GetAnalytics failed: %v", err)
	}

	if resp.Year != 2024 || resp.Month != 2 || resp.DaysInMonth != 29 || resp.ElapsedDays != 29 || resp.IsCurrentMonth {
		t.Fatalf("unexpected period metadata: %+v", resp)
	}
	if resp.CurrencySymbol != "NT$" || resp.CurrencyDecimals != 0 {
		t.Fatalf("unexpected currency: %q %d", resp.CurrencySymbol, resp.CurrencyDecimals)
	}
	if !repo.prevStart.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) || !repo.prevEnd.Equal(time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected prev range: %v .. %v", repo.prevStart, repo.prevEnd)
	}
	if !repo.trailingStart.Equal(time.Date(2023, 11, 1, 0, 0, 0, 0, time.UTC)) || !repo.trailingEnd.Equal(time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected trailing range: %v .. %v", repo.trailingStart, repo.trailingEnd)
	}

	// Summary: income=1200, expense=770, balance=430
	assertFloatNear(t, "summary.income", resp.Summary.Income, 1200)
	assertFloatNear(t, "summary.expense", resp.Summary.Expense, 770)
	assertFloatNear(t, "summary.balance", resp.Summary.Balance, 430)
	assertPtrFloatNear(t, "summary.savings_rate", resp.Summary.SavingsRate, 35.83) // 430/1200*100
	assertFloatNear(t, "summary.prev_income", resp.Summary.PrevIncome, 1000)
	assertFloatNear(t, "summary.prev_expense", resp.Summary.PrevExpense, 500)
	assertFloatNear(t, "summary.prev_balance", resp.Summary.PrevBalance, 500)
	assertPtrFloatNear(t, "summary.prev_savings_rate", resp.Summary.PrevSavingsRate, 50)
	assertPtrFloatNear(t, "summary.income_mom_pct", resp.Summary.IncomeMoMPct, 20)
	assertPtrFloatNear(t, "summary.expense_mom_pct", resp.Summary.ExpenseMoMPct, 54)
	assertFloatNear(t, "summary.daily_avg_expense", resp.Summary.DailyAvgExpense, 26.55) // 770/29
	if resp.Summary.ProjectedExpense != nil {
		t.Fatalf("expected nil projected_expense for past month, got %v", *resp.Summary.ProjectedExpense)
	}
	if resp.Summary.TransactionCount != 10 {
		t.Fatalf("transaction_count = %d, want 10", resp.Summary.TransactionCount)
	}

	// Daily series
	if len(resp.DailySeries) != 29 {
		t.Fatalf("len(daily_series) = %d, want 29", len(resp.DailySeries))
	}
	day1 := resp.DailySeries[0]
	if day1.Date != "2024-02-01" || day1.Day != 1 || day1.Weekday != 4 {
		t.Fatalf("unexpected day 1 metadata: %+v", day1)
	}
	assertFloatNear(t, "day1.income", day1.Income, 1000)
	assertFloatNear(t, "day1.expense", day1.Expense, 300)
	assertFloatNear(t, "day1.net", day1.Net, 700)
	assertFloatNear(t, "day1.cumulative_balance", day1.CumulativeBalance, 700)

	day29 := resp.DailySeries[28]
	assertFloatNear(t, "day29.cumulative_balance", day29.CumulativeBalance, 430)

	// Weekday stats:
	// Sun(0): Feb 4 -> 50 across 4 Sundays -> avg 12.5
	// Thu(4): Feb 1 (300) + Feb 8 (10) -> 310 across 5 Thursdays -> avg 62
	// Sat(6): Feb 3 -> 150 across 4 Saturdays -> avg 37.5
	// Mon-Fri total = 300+100+100+40+20+10 = 570 across 21 days -> 27.14
	// Sat-Sun total = 150+50 = 200 across 8 days -> 25.00
	if len(resp.WeekdayStats) != 7 {
		t.Fatalf("len(weekday_stats) = %d, want 7", len(resp.WeekdayStats))
	}
	if resp.WeekdayStats[4].DayCount != 5 {
		t.Fatalf("Thursday day_count = %d, want 5", resp.WeekdayStats[4].DayCount)
	}
	assertFloatNear(t, "Thursday total_expense", resp.WeekdayStats[4].TotalExpense, 310)
	assertFloatNear(t, "Thursday avg_expense", resp.WeekdayStats[4].AvgExpense, 62)
	assertFloatNear(t, "weekday_avg_expense", resp.WeekdayAvgExpense, 27.14)
	assertFloatNear(t, "weekend_avg_expense", resp.WeekendAvgExpense, 25)

	// Categories
	if len(resp.IncomeCategories) != 2 {
		t.Fatalf("len(income_categories) = %d, want 2", len(resp.IncomeCategories))
	}
	if resp.IncomeCategories[0].CategoryName != "salary" || resp.IncomeCategories[1].CategoryName != "other income" {
		t.Fatalf("unexpected income categories: %+v", resp.IncomeCategories)
	}

	if len(resp.ExpenseCategories) != 7 {
		t.Fatalf("len(expense_categories) = %d, want 7", len(resp.ExpenseCategories))
	}
	if resp.ExpenseCategories[0].CategoryName != "rent" || resp.ExpenseCategories[1].CategoryName != "food" {
		t.Fatalf("unexpected top expense categories: %+v", resp.ExpenseCategories)
	}
	if resp.ExpenseCategories[1].Count != 2 {
		t.Fatalf("food count = %d, want 2", resp.ExpenseCategories[1].Count)
	}
	assertFloatNear(t, "food amount", resp.ExpenseCategories[1].Amount, 200)
	assertFloatNear(t, "food pct", resp.ExpenseCategories[1].Percentage, 200.0/770.0*100)
	if resp.ExpenseCategories[6].CategoryName != "other expense" {
		t.Fatalf("expected fallback 'other expense', got %q", resp.ExpenseCategories[6].CategoryName)
	}

	// Category trends: capped at 6 (rent, food, shopping, transport, bills, health; shopping tie-breaks before transport alphabetically)
	if len(resp.CategoryTrends) != 6 {
		t.Fatalf("len(category_trends) = %d, want 6", len(resp.CategoryTrends))
	}
	if resp.CategoryTrends[0].CategoryName != "rent" {
		t.Fatalf("expected rent first in trends, got %+v", resp.CategoryTrends[0])
	}
	assertPtrFloatNear(t, "rent change_pct", resp.CategoryTrends[0].ChangePct, 0)
	if resp.CategoryTrends[1].CategoryName != "food" {
		t.Fatalf("expected food second in trends, got %+v", resp.CategoryTrends[1])
	}
	assertPtrFloatNear(t, "food change_pct", resp.CategoryTrends[1].ChangePct, 33.33)
	if resp.CategoryTrends[2].CategoryName != "shopping" || resp.CategoryTrends[2].ChangePct != nil {
		t.Fatalf("expected shopping with nil change_pct (no trailing spend), got %+v", resp.CategoryTrends[2])
	}

	// Top expenses: capped at 5, sorted by amount DESC, date DESC, id DESC
	if len(resp.TopExpenses) != 5 {
		t.Fatalf("len(top_expenses) = %d, want 5", len(resp.TopExpenses))
	}
	// Expected order: ID 10 (300), ID 11 (150), ID 14 (100, Feb 5), ID 13 (100, Feb 2), ID 12 (50)
	wantTopIDs := []uuid.UUID{testutil.UUID(10), testutil.UUID(11), testutil.UUID(14), testutil.UUID(13), testutil.UUID(12)}
	for i, wantID := range wantTopIDs {
		if resp.TopExpenses[i].ID != wantID {
			t.Fatalf("top_expenses[%d].ID = %d, want %d", i, resp.TopExpenses[i].ID, wantID)
		}
	}

	// Verify JSON serialization produces expected keys and non-null slices
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal(resp) failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	for _, key := range []string{
		"year", "month", "days_in_month", "elapsed_days", "is_current_month",
		"currency_symbol", "currency_decimals", "summary", "daily_series",
		"weekday_stats", "weekday_avg_expense", "weekend_avg_expense",
		"expense_categories", "income_categories", "category_trends", "top_expenses",
	} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing JSON key %q", key)
		}
	}
}

func TestGetAnalytics_CurrentAndFutureAndEmptyEdgeCases(t *testing.T) {
	user := &model.User{
		ID:       testutil.UUID(7),
		Timezone: "Asia/Taipei",
		Currency: &model.Currency{Code: "USD", Symbol: "$", Decimals: 2},
	}

	t.Run("current month defaults when year/month are 0 and computes projected_expense", func(t *testing.T) {
		now := user.Now()
		d := ptrDate(now.Year(), int(now.Month()), 1)
		repo := &fakeTxRepo{
			monthlyItems: []model.Transaction{
				{ID: testutil.UUID(1), UserID: testutil.UUID(7), Type: model.TypeExpense, Amount: 100, Date: d},
			},
		}
		svc := &TransactionService{txRepo: repo, userRepo: &fakeUserRepo{user: user}}

		resp, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 0, 0)
		if err != nil {
			t.Fatalf("GetAnalytics failed: %v", err)
		}
		if !resp.IsCurrentMonth {
			t.Fatalf("expected is_current_month=true")
		}
		if resp.Year != now.Year() || resp.Month != int(now.Month()) {
			t.Fatalf("got %d-%d, want %d-%d", resp.Year, resp.Month, now.Year(), int(now.Month()))
		}
		if resp.ElapsedDays != now.Day() {
			t.Fatalf("elapsed_days = %d, want %d", resp.ElapsedDays, now.Day())
		}
		wantDailyAvg := round2(100.0 / float64(now.Day()))
		assertFloatNear(t, "daily_avg_expense", resp.Summary.DailyAvgExpense, wantDailyAvg)
		assertPtrFloatNear(t, "projected_expense", resp.Summary.ProjectedExpense, round2(wantDailyAvg*float64(resp.DaysInMonth)))
		if resp.Summary.SavingsRate != nil {
			t.Fatalf("expected nil savings_rate when income=0")
		}
		if resp.Summary.IncomeMoMPct != nil || resp.Summary.ExpenseMoMPct != nil || resp.Summary.PrevSavingsRate != nil {
			t.Fatalf("expected nil MoM and prev_savings_rate when prev totals are 0")
		}
	})

	t.Run("future month has elapsed_days=0 and zero weekday counts", func(t *testing.T) {
		futureYear := user.Now().Year() + 1
		repo := &fakeTxRepo{}
		svc := &TransactionService{txRepo: repo, userRepo: &fakeUserRepo{user: user}}

		resp, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), futureYear, 5)
		if err != nil {
			t.Fatalf("GetAnalytics failed: %v", err)
		}
		if resp.IsCurrentMonth || resp.ElapsedDays != 0 || resp.DaysInMonth != 31 {
			t.Fatalf("unexpected future month fields: isCurrent=%v elapsed=%d days=%d", resp.IsCurrentMonth, resp.ElapsedDays, resp.DaysInMonth)
		}
		if resp.Summary.DailyAvgExpense != 0 || resp.Summary.ProjectedExpense != nil {
			t.Fatalf("expected 0 daily_avg and nil projected_expense")
		}
		for _, ws := range resp.WeekdayStats {
			if ws.DayCount != 0 || ws.AvgExpense != 0 || ws.TotalExpense != 0 {
				t.Fatalf("expected zeroed weekday stat for future month: %+v", ws)
			}
		}
		if resp.WeekdayAvgExpense != 0 || resp.WeekendAvgExpense != 0 {
			t.Fatalf("expected zero weekday/weekend averages")
		}
		if len(resp.ExpenseCategories) != 0 || len(resp.IncomeCategories) != 0 || len(resp.CategoryTrends) != 0 || len(resp.TopExpenses) != 0 {
			t.Fatalf("expected empty category/top slices")
		}
	})

	t.Run("top_expenses tie breaking by date DESC then id DESC", func(t *testing.T) {
		repo := &fakeTxRepo{
			monthlyItems: []model.Transaction{
				{ID: testutil.UUID(1), Type: model.TypeExpense, Amount: 50, Date: ptrDate(2024, 3, 10)},
				{ID: testutil.UUID(3), Type: model.TypeExpense, Amount: 50, Date: ptrDate(2024, 3, 12)},
				{ID: testutil.UUID(2), Type: model.TypeExpense, Amount: 50, Date: ptrDate(2024, 3, 12)},
				{ID: testutil.UUID(4), Type: model.TypeExpense, Amount: 50, Date: nil},
			},
		}
		svc := &TransactionService{txRepo: repo, userRepo: &fakeUserRepo{user: user}}
		resp, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 2024, 3)
		if err != nil {
			t.Fatalf("GetAnalytics failed: %v", err)
		}
		want := []uuid.UUID{testutil.UUID(3), testutil.UUID(2), testutil.UUID(1), testutil.UUID(4)}
		for i, id := range want {
			if resp.TopExpenses[i].ID != id {
				t.Fatalf("top_expenses[%d].ID = %d, want %d", i, resp.TopExpenses[i].ID, id)
			}
		}
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		sentinel := errors.New("db failure")
		svc := &TransactionService{txRepo: &fakeTxRepo{}, userRepo: &fakeUserRepo{err: sentinel}}
		if _, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 2024, 3); !errors.Is(err, sentinel) {
			t.Fatalf("expected userRepo error, got %v", err)
		}

		svc = &TransactionService{txRepo: &fakeTxRepo{monthlyErr: sentinel}, userRepo: &fakeUserRepo{user: user}}
		if _, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 2024, 3); !errors.Is(err, sentinel) {
			t.Fatalf("expected monthlyErr, got %v", err)
		}

		svc = &TransactionService{txRepo: &fakeTxRepo{aggErr: sentinel}, userRepo: &fakeUserRepo{user: user}}
		if _, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 2024, 3); !errors.Is(err, sentinel) {
			t.Fatalf("expected aggErr, got %v", err)
		}

		svc = &TransactionService{txRepo: &fakeTxRepo{catAggErr: sentinel}, userRepo: &fakeUserRepo{user: user}}
		if _, err := svc.GetAnalytics(context.Background(), testutil.UUID(7), 2024, 3); !errors.Is(err, sentinel) {
			t.Fatalf("expected catAggErr, got %v", err)
		}
	})
}

type fakeTxCategoryFinder struct {
	categories map[uuid.UUID]*model.Category
}

func (f *fakeTxCategoryFinder) FindCategoryByID(_ context.Context, id uuid.UUID) (*model.Category, error) {
	c, ok := f.categories[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return c, nil
}

func TestTransactionServiceCategoryValidation(t *testing.T) {
	ownerID := testutil.UUID(1)
	otherID := testutil.UUID(2)
	catFinder := &fakeTxCategoryFinder{
		categories: map[uuid.UUID]*model.Category{
			testutil.UUID(1): {ID: testutil.UUID(1), UserID: nil, Type: model.TypeExpense, Name: "food"},
			testutil.UUID(2): {ID: testutil.UUID(2), UserID: &ownerID, Type: model.TypeExpense, Name: "boba"},
			testutil.UUID(3): {ID: testutil.UUID(3), UserID: &otherID, Type: model.TypeExpense, Name: "private-other"},
			testutil.UUID(4): {ID: testutil.UUID(4), UserID: &ownerID, Type: model.TypeIncome, Name: "salary"},
		},
	}

	txRepo := &fakeTxRepo{
		findByIDTx: &model.Transaction{ID: testutil.UUID(10), UserID: ownerID, Type: model.TypeExpense},
	}
	svc := &TransactionService{txRepo: txRepo, userRepo: &fakeUserRepo{user: &model.User{ID: ownerID}}}
	svc.SetCategoryFinder(catFinder)
	ctx := context.Background()

	// Create rejects another user's private category
	_, err := svc.Create(ctx, ownerID, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(3),
		Amount:     100,
		Date:       "2026-03-01",
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Create with other user's category: got %v, want ErrForbidden", err)
	}

	// Create rejects wrong category type
	_, err = svc.Create(ctx, ownerID, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(4),
		Amount:     100,
		Date:       "2026-03-01",
	})
	if !errors.Is(err, ErrInvalidCategoryType) {
		t.Fatalf("Create with wrong category type: got %v, want ErrInvalidCategoryType", err)
	}

	// Create succeeds with owned custom category
	if _, err := svc.Create(ctx, ownerID, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(2),
		Amount:     100,
		Date:       "2026-03-01",
	}); err != nil {
		t.Fatalf("Create with owned category failed: %v", err)
	}

	// UpdateOwned rejects another user's private category
	err = svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), dto.UpdateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(3),
		Amount:     50,
		Date:       "2026-03-01",
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("UpdateOwned with other user's category: got %v, want ErrForbidden", err)
	}

	// UpdateOwned rejects wrong category type
	err = svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), dto.UpdateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(4),
		Amount:     50,
		Date:       "2026-03-01",
	})
	if !errors.Is(err, ErrInvalidCategoryType) {
		t.Fatalf("UpdateOwned with wrong category type: got %v, want ErrInvalidCategoryType", err)
	}

	// UpdateOwned succeeds with global category
	if err := svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), dto.UpdateTransactionRequest{
		Type:       model.TypeExpense,
		CategoryID: testutil.UUID(1),
		Amount:     50,
		Date:       "2026-03-01",
	}); err != nil {
		t.Fatalf("UpdateOwned with global category failed: %v", err)
	}
}

type fakeOwnedLedgers map[uuid.UUID]*model.Ledger

func (f fakeOwnedLedgers) FindOwned(_ context.Context, userID, ledgerID uuid.UUID) (*model.Ledger, error) {
	l, ok := f[ledgerID]
	if !ok || l.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	return l, nil
}

func TestTransactionService_UpdateOwnedMovesToAnotherLedger(t *testing.T) {
	ownerID := testutil.UUID(1)
	txRepo := &fakeTxRepo{findByIDTx: &model.Transaction{ID: testutil.UUID(10), UserID: ownerID, LedgerID: testutil.UUID(100), Type: model.TypeExpense}}
	svc := &TransactionService{txRepo: txRepo, userRepo: &fakeUserRepo{user: &model.User{ID: ownerID}}}
	svc.SetCategoryFinder(&fakeTxCategoryFinder{categories: map[uuid.UUID]*model.Category{
		testutil.UUID(1): {ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food"},
	}})
	svc.SetLedgerFinder(fakeOwnedLedgers{
		testutil.UUID(100): {ID: testutil.UUID(100), UserID: ownerID},
		testutil.UUID(101): {ID: testutil.UUID(101), UserID: ownerID},
		testutil.UUID(102): {ID: testutil.UUID(102), UserID: ownerID, Archived: true},
		testutil.UUID(200): {ID: testutil.UUID(200), UserID: testutil.UUID(2)},
	})
	ctx := context.Background()
	req := func(ledgerID uuid.UUID) dto.UpdateTransactionRequest {
		return dto.UpdateTransactionRequest{
			Type: model.TypeExpense, CategoryID: testutil.UUID(1), Amount: 50, Date: "2026-03-01", Note: "lunch", LedgerID: &ledgerID,
		}
	}

	if err := svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), req(testutil.UUID(101))); err != nil {
		t.Fatalf("move to own ledger: %v", err)
	}
	if txRepo.updatedFields["ledger_id"] != testutil.UUID(101) {
		t.Fatalf("updated fields = %v, want ledger_id 101", txRepo.updatedFields)
	}

	for _, target := range []uuid.UUID{testutil.UUID(102), testutil.UUID(200), testutil.UUID(999)} {
		txRepo.updatedFields = nil
		if err := svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), req(target)); !errors.Is(err, ErrLedgerUnavailable) {
			t.Fatalf("move to ledger %d: err = %v, want ErrLedgerUnavailable", target, err)
		}
		if txRepo.updatedFields != nil {
			t.Fatalf("move to ledger %d must not save anything", target)
		}
	}

	txRepo.updatedFields = nil
	if err := svc.UpdateOwned(ctx, ownerID, testutil.UUID(10), req(testutil.UUID(100))); err != nil {
		t.Fatalf("same ledger: %v", err)
	}
	if _, moved := txRepo.updatedFields["ledger_id"]; moved {
		t.Fatal("keeping the same ledger should not write ledger_id")
	}
}

// fakeBulkDeleteRepo answers BulkDeleteByUserAndIDs like the real repository: only rows owned by userID are deleted.
type fakeBulkDeleteRepo struct {
	fakeTxRepo
	owners map[uuid.UUID]uuid.UUID
}

func (f *fakeBulkDeleteRepo) BulkUpdateCategory(_ context.Context, _ uuid.UUID, _ []uuid.UUID, _ uuid.UUID, _ model.TransactionType) (int64, []model.Transaction, error) {
	return 0, nil, nil
}

func (f *fakeBulkDeleteRepo) BulkDeleteByUserAndIDs(_ context.Context, userID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	var deleted []uuid.UUID
	for _, id := range ids {
		if owner, ok := f.owners[id]; ok && owner == userID {
			deleted = append(deleted, id)
		}
	}
	return deleted, nil
}

func TestTransactionServiceBulkDeleteOnlyRemovesDeletedIDsFromIndex(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	userA := testutil.UUID(1)
	userB := testutil.UUID(2)
	ownID := testutil.UUID(10)
	otherID := testutil.UUID(11)
	repo := &fakeBulkDeleteRepo{owners: map[uuid.UUID]uuid.UUID{ownID: userA, otherID: userB}}

	searchSvc := NewSearchService(&config.Config{MeiliHost: srv.URL}, nil)
	svc := &TransactionService{txRepo: repo}
	svc.SetSearchService(searchSvc)

	affected, err := svc.BulkDelete(context.Background(), userA, dto.BulkDeleteRequest{IDs: []uuid.UUID{ownID, otherID}})
	if err != nil {
		t.Fatalf("BulkDelete failed: %v", err)
	}
	searchSvc.Wait()

	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 {
		t.Fatalf("index requests = %v, want exactly one delete", requests)
	}
	if !strings.HasSuffix(requests[0], "/documents/"+ownID.String()) {
		t.Fatalf("index request = %q, want delete of own id %s", requests[0], ownID)
	}
	for _, req := range requests {
		if strings.Contains(req, otherID.String()) {
			t.Fatalf("other user's transaction was removed from index: %q", req)
		}
	}
}

// 2425 of 17770 is 13.6466%. Rounded to 13.65 first, it would show as 13.7 in Analytics
// but 13.6 on the dashboard.
func TestBuildCategoryBreakdown_DoesNotRoundPercentages(t *testing.T) {
	items := buildCategoryBreakdown(map[string]*categoryAcc{
		"food": {name: "food", amount: money.FromFloat(2425)},
	}, 17770)

	if got := fmt.Sprintf("%.1f", items[0].Percentage); got != "13.6" {
		t.Errorf("percentage shows as %s, want 13.6", got)
	}
}
