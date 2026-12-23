package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestSplitShares(t *testing.T) {
	tests := []struct {
		total            float64
		others, decimals int
		own, each        float64
	}{
		{1200, 2, 0, 400, 400},
		{1000, 2, 0, 334, 333},
		{100, 2, 2, 33.34, 33.33},
		{0.3, 2, 2, 0.1, 0.1},
		{1000.5, 2, 0, 334.5, 333},
	}
	for _, tt := range tests {
		own, each, err := splitShares(tt.total, tt.others, tt.decimals)
		if err != nil {
			t.Fatal(err)
		}
		if own.Float64() != tt.own || each.Float64() != tt.each {
			t.Errorf("splitShares(%v, %d) = %v, %v; want %v, %v", tt.total, tt.others, own.Float64(), each.Float64(), tt.own, tt.each)
		}
		if own+each*money.Cents(tt.others) != money.FromFloat(tt.total) {
			t.Errorf("shares of %v do not add up", tt.total)
		}
	}
	if _, _, err := splitShares(2, 2, 0); !errors.Is(err, ErrSplitTooSmall) {
		t.Errorf("got %v, want ErrSplitTooSmall", err)
	}
}

func newSplitTestService() (*DebtService, *fakeDebtRepo, *model.User, *fakeCategoryRepo) {
	user := &model.User{ID: testutil.UUID(1), Timezone: "UTC"}
	categories := newFakeCategoryRepo()
	for i, name := range []string{"food", "other expense"} {
		id := testutil.UUID(10 + i)
		categories.categories[id] = &model.Category{ID: id, Name: name, Type: model.TypeExpense}
	}
	repo := &fakeDebtRepo{}
	return newDebtServiceWithDeps(repo, &fakeUserRepo{user: user}, categories), repo, user, categories
}

func TestSplitBill(t *testing.T) {
	svc, repo, user, _ := newSplitTestService()
	food := testutil.UUID(10)

	got, err := svc.SplitBill(context.Background(), user.ID, dto.SplitBillRequest{
		Total: 100, People: []string{"Alex", " alex ", "Budi"}, CategoryID: &food, Date: "2026-12-20", Note: "dinner #trip",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.YourShare != 33.34 || len(got.Debts) != 2 || got.Debts[0].Amount != 33.33 {
		t.Fatalf("unexpected split: %+v", got)
	}
	expense := repo.expenses[0]
	if *expense.CategoryID != food || !expense.Reviewed || expense.Note != "dinner #trip" || string(expense.Tags) != `["trip"]` {
		t.Errorf("unexpected expense: %+v", expense)
	}
	for _, d := range repo.debts {
		if d.Direction != model.DebtDirectionLent || d.Note != "dinner #trip" || d.Date.Format("2006-01-02") != "2026-12-20" {
			t.Errorf("unexpected IOU: %+v", d)
		}
	}
}

func TestSplitBill_WithoutCategoryOrNote(t *testing.T) {
	svc, repo, user, _ := newSplitTestService()
	for _, note := range []string{"karaoke", ""} {
		if _, err := svc.SplitBill(context.Background(), user.ID, dto.SplitBillRequest{Total: 90, People: []string{"Alex", "Budi"}, Note: note}); err != nil {
			t.Fatal(err)
		}
	}
	unclear, unnamed := repo.expenses[0], repo.expenses[1]
	if *unclear.CategoryID != testutil.UUID(11) || unclear.Reviewed {
		t.Errorf("an unknown note should land in other expense, for review: %+v", unclear)
	}
	if unnamed.Note != "Split: Alex, Budi" || !unnamed.Reviewed {
		t.Errorf("a split without a note has nothing to review: %+v", unnamed)
	}
}

func TestSplitBill_Rejects(t *testing.T) {
	svc, repo, user, categories := newSplitTestService()
	stranger, foreign := testutil.UUID(2), testutil.UUID(20)
	categories.categories[foreign] = &model.Category{ID: foreign, UserID: &stranger, Name: "private", Type: model.TypeExpense}
	income := testutil.UUID(21)
	categories.categories[income] = &model.Category{ID: income, Name: "salary", Type: model.TypeIncome}
	crowd := make([]string, maxSplitPeople+1)
	for i := range crowd {
		crowd[i] = fmt.Sprintf("Person %d", i)
	}
	alex := []string{"Alex"}

	tests := map[string]struct {
		req  dto.SplitBillRequest
		want error
	}{
		"no names":            {dto.SplitBillRequest{Total: 100, People: []string{" "}}, ErrInvalidCounterparty},
		"too many people":     {dto.SplitBillRequest{Total: 1000, People: crowd}, ErrTooManyPeople},
		"too small":           {dto.SplitBillRequest{Total: 0.01, People: alex}, ErrSplitTooSmall},
		"zero":                {dto.SplitBillRequest{People: alex}, ErrInvalidDebtAmount},
		"bad date":            {dto.SplitBillRequest{Total: 100, People: alex, Date: "20 Dec"}, ErrInvalidDate},
		"stranger's category": {dto.SplitBillRequest{Total: 100, People: alex, CategoryID: &foreign}, ErrInvalidCategoryType},
		"income category":     {dto.SplitBillRequest{Total: 100, People: alex, CategoryID: &income}, ErrInvalidCategoryType},
		"unknown category":    {dto.SplitBillRequest{Total: 100, People: alex, CategoryID: ptrUUID(uuid.New())}, ErrInvalidCategoryType},
	}
	for name, tt := range tests {
		if _, err := svc.SplitBill(context.Background(), user.ID, tt.req); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", name, err, tt.want)
		}
	}
	if len(repo.debts) != 0 || len(repo.expenses) != 0 {
		t.Error("a rejected split saved something")
	}
}
