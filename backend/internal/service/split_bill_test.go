package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

// splitPeople names people who share equally.
func splitPeople(names ...string) []dto.SplitPerson {
	people := make([]dto.SplitPerson, 0, len(names))
	for _, name := range names {
		people = append(people, dto.SplitPerson{Name: name})
	}
	return people
}

func splitPersonWith(name string, amount float64) dto.SplitPerson {
	return dto.SplitPerson{Name: name, Amount: &amount}
}

func TestSplitShares(t *testing.T) {
	alex300, budi500 := splitPersonWith("Alex", 300), splitPersonWith("Budi", 500)
	cindy := dto.SplitPerson{Name: "Cindy"}
	tests := []struct {
		total    float64
		people   []dto.SplitPerson
		decimals int
		own      float64
		shares   []float64
		err      error
	}{
		{1200, splitPeople("a", "b"), 0, 400, []float64{400, 400}, nil},
		{1000, splitPeople("a", "b"), 0, 334, []float64{333, 333}, nil},
		{100, splitPeople("a", "b"), 2, 33.34, []float64{33.33, 33.33}, nil},
		{0.3, splitPeople("a", "b"), 2, 0.1, []float64{0.1, 0.1}, nil},
		{1000.5, splitPeople("a", "b"), 0, 334.5, []float64{333, 333}, nil},
		{2, splitPeople("a", "b"), 0, 0, nil, ErrSplitTooSmall},
		{1200, []dto.SplitPerson{alex300, budi500}, 0, 400, []float64{300, 500}, nil},
		{1200, []dto.SplitPerson{alex300, cindy}, 0, 450, []float64{300, 450}, nil},
		{1001, []dto.SplitPerson{cindy, alex300}, 0, 351, []float64{350, 300}, nil},
		{801, []dto.SplitPerson{alex300, budi500}, 0, 1, []float64{300, 500}, nil},
		{801, []dto.SplitPerson{alex300, budi500, cindy}, 0, 0, nil, ErrSplitTooSmall},
		{800, []dto.SplitPerson{alex300, budi500}, 0, 0, nil, ErrSplitAmounts},
		{700, []dto.SplitPerson{alex300, budi500}, 0, 0, nil, ErrSplitAmounts},
		{700, []dto.SplitPerson{splitPersonWith("Alex", -300)}, 0, 0, nil, ErrSplitAmounts},
	}
	for _, tt := range tests {
		own, shares, err := splitShares(tt.total, tt.people, tt.decimals)
		if !errors.Is(err, tt.err) {
			t.Errorf("splitShares(%v, %+v): got error %v, want %v", tt.total, tt.people, err, tt.err)
		}
		if err != nil {
			continue
		}
		sum := own
		got := make([]float64, 0, len(shares))
		for _, share := range shares {
			sum += share
			got = append(got, share.Float64())
		}
		if own.Float64() != tt.own || !slices.Equal(got, tt.shares) {
			t.Errorf("splitShares(%v) = %v, %v; want %v, %v", tt.total, own.Float64(), got, tt.own, tt.shares)
		}
		if sum != money.FromFloat(tt.total) {
			t.Errorf("shares of %v do not add up", tt.total)
		}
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
		Total: 100, People: splitPeople("Alex", " alex ", "Budi"), CategoryID: &food, Date: "2026-12-20", Note: "dinner #trip",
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
		if _, err := svc.SplitBill(context.Background(), user.ID, dto.SplitBillRequest{Total: 90, People: splitPeople("Alex", "Budi"), Note: note}); err != nil {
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
	crowd := make([]dto.SplitPerson, maxSplitPeople+1)
	for i := range crowd {
		crowd[i].Name = fmt.Sprintf("Person %d", i)
	}
	alex := splitPeople("Alex")

	tests := map[string]struct {
		req  dto.SplitBillRequest
		want error
	}{
		"no names":            {dto.SplitBillRequest{Total: 100, People: splitPeople(" ")}, ErrInvalidCounterparty},
		"too many people":     {dto.SplitBillRequest{Total: 1000, People: crowd}, ErrTooManyPeople},
		"too small":           {dto.SplitBillRequest{Total: 0.01, People: alex}, ErrSplitTooSmall},
		"repeated person":     {dto.SplitBillRequest{Total: 100, People: []dto.SplitPerson{splitPersonWith("Alex", 30), {Name: "alex"}}}, ErrSplitAmounts},
		"amounts over total":  {dto.SplitBillRequest{Total: 100, People: []dto.SplitPerson{splitPersonWith("Alex", 100)}}, ErrSplitAmounts},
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
