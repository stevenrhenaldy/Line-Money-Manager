package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/gorm"
)

type fakeDebtRepo struct {
	debts    map[uuid.UUID]*model.Debt
	expenses []*model.Transaction
	nextID   int
}

func (f *fakeDebtRepo) ListByLedger(_ context.Context, userID, ledgerID uuid.UUID, status string) ([]model.Debt, error) {
	var out []model.Debt
	for _, d := range f.debts {
		if d.UserID != userID || d.LedgerID != ledgerID {
			continue
		}
		if status == "open" && d.Status == model.DebtStatusSettled {
			continue
		}
		if status == "settled" && d.Status != model.DebtStatusSettled {
			continue
		}
		out = append(out, *d)
	}
	return out, nil
}

func (f *fakeDebtRepo) FindByIDAndUser(_ context.Context, id, userID uuid.UUID) (*model.Debt, error) {
	d, ok := f.debts[id]
	if !ok || d.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *d
	return &cp, nil
}

func (f *fakeDebtRepo) FindOpenByCounterparty(_ context.Context, userID, ledgerID uuid.UUID, key string) ([]model.Debt, error) {
	var out []model.Debt
	for _, d := range f.debts {
		if d.UserID == userID && d.LedgerID == ledgerID && d.CounterpartyKey == key && d.Status != model.DebtStatusSettled {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (f *fakeDebtRepo) Create(_ context.Context, debt *model.Debt) error {
	if f.debts == nil {
		f.debts = make(map[uuid.UUID]*model.Debt)
	}
	f.nextID++
	debt.ID = testutil.UUID(f.nextID)
	cp := *debt
	f.debts[debt.ID] = &cp
	return nil
}

func (f *fakeDebtRepo) RecordPayment(_ context.Context, userID, debtID uuid.UUID, amount float64, settleAll bool, date time.Time, note string) (*model.Debt, float64, error) {
	d, ok := f.debts[debtID]
	if !ok || d.UserID != userID {
		return nil, 0, gorm.ErrRecordNotFound
	}
	rem := money.Round2(d.Amount - d.PaidAmount)
	if rem <= 0 || d.Status == model.DebtStatusSettled {
		return nil, 0, repository.ErrDebtAlreadySettled
	}
	applied := amount
	if settleAll {
		applied = rem
	} else if applied <= 0 || applied > rem+0.0001 {
		return nil, 0, repository.ErrPaymentExceedsRemaining
	}
	d.PaidAmount = money.Round2(d.PaidAmount + applied)
	if money.Round2(d.Amount-d.PaidAmount) <= 0.0001 {
		d.PaidAmount = d.Amount
		d.Status = model.DebtStatusSettled
	} else {
		d.Status = model.DebtStatusPartial
	}
	d.Payments = append(d.Payments, model.DebtPayment{
		ID:     testutil.UUID(len(d.Payments) + 1),
		DebtID: d.ID,
		UserID: userID,
		Amount: applied,
		Date:   date,
		Note:   note,
	})
	cp := *d
	return &cp, applied, nil
}

func (f *fakeDebtRepo) Update(_ context.Context, userID, debtID uuid.UUID, u repository.DebtUpdate) (*model.Debt, error) {
	d, ok := f.debts[debtID]
	if !ok || d.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	if u.Amount+0.0001 < d.PaidAmount {
		return nil, repository.ErrDebtAmountBelowPaid
	}
	d.Direction = u.Direction
	d.Counterparty = u.Counterparty
	d.CounterpartyKey = u.CounterpartyKey
	d.Amount = u.Amount
	d.Date = u.Date
	d.DueDate = u.DueDate
	d.Note = u.Note
	d.Status = model.DebtStatusFor(d.Amount, d.PaidAmount)
	cp := *d
	return &cp, nil
}

func (f *fakeDebtRepo) DeleteByIDAndUser(_ context.Context, id, userID uuid.UUID) (int64, error) {
	d, ok := f.debts[id]
	if !ok || d.UserID != userID {
		return 0, nil
	}
	delete(f.debts, id)
	return 1, nil
}

func (f *fakeDebtRepo) CreateSplit(ctx context.Context, expense *model.Transaction, debts []model.Debt) error {
	expense.ID = testutil.UUID(900 + len(f.expenses))
	f.expenses = append(f.expenses, expense)
	for i := range debts {
		debts[i].SplitTransactionID = &expense.ID
		if err := f.Create(ctx, &debts[i]); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeDebtRepo) SplitExisting(context.Context, uuid.UUID, uuid.UUID, func(*model.Transaction) (float64, []model.Debt, error)) (*model.Transaction, []model.Debt, error) {
	return nil, nil, gorm.ErrRecordNotFound
}

func (f *fakeDebtRepo) MergeSplit(context.Context, uuid.UUID, uuid.UUID) (*model.Transaction, error) {
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeDebtRepo) ListSplitDebts(context.Context, uuid.UUID, []uuid.UUID) ([]model.Debt, error) {
	return nil, nil
}

func (f *fakeDebtRepo) DeleteSplit(context.Context, uuid.UUID, uuid.UUID) error {
	return gorm.ErrRecordNotFound
}

func (f *fakeDebtRepo) UndoPayment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*model.Debt, *uuid.UUID, error) {
	return nil, nil, gorm.ErrRecordNotFound
}

func (f *fakeDebtRepo) SettleAsExpense(
	ctx context.Context,
	userID, debtID uuid.UUID,
	date time.Time,
	paymentNote string,
	newExpense func(debt *model.Debt, settled float64) *model.Transaction,
) (*model.Debt, *model.Transaction, error) {
	before, err := f.FindByIDAndUser(ctx, debtID, userID)
	if err != nil {
		return nil, nil, err
	}
	updated, settled, err := f.RecordPayment(ctx, userID, debtID, 0, true, date, paymentNote)
	if err != nil {
		return nil, nil, err
	}
	expense := newExpense(before, settled)
	f.expenses = append(f.expenses, expense)
	return updated, expense, nil
}

func TestDebtService_LifecycleAndWriteOff(t *testing.T) {
	user := &model.User{
		ID:       testutil.UUID(1),
		Timezone: "Asia/Taipei",
		Currency: &model.Currency{Code: "TWD", Symbol: "NT$", Decimals: 0},
	}
	repo := &fakeDebtRepo{}
	catLister := &fakeInvoiceCategoryLister{
		cats: []model.Category{
			{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food"},
			{ID: testutil.UUID(5), Type: model.TypeExpense, Name: "other expense"},
		},
	}
	svc := newDebtServiceWithDeps(repo, &fakeUserRepo{user: user}, catLister)
	ctx := context.Background()

	d1, err := svc.Create(ctx, testutil.UUID(1), dto.CreateDebtRequest{
		Direction:    model.DebtDirectionLent,
		Counterparty: "Alex",
		Amount:       1000,
		Note:         "Dinner",
	})
	if err != nil {
		t.Fatalf("Create lent failed: %v", err)
	}
	d2, err := svc.Create(ctx, testutil.UUID(1), dto.CreateDebtRequest{
		Direction:    model.DebtDirectionBorrowed,
		Counterparty: "alex",
		Amount:       300,
		Note:         "Taxi",
	})
	if err != nil {
		t.Fatalf("Create borrowed failed: %v", err)
	}

	list, err := svc.List(ctx, testutil.UUID(1), "")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if list.TotalOwedToYou != 1000 || list.TotalYouOwe != 300 || list.NetBalance != 700 {
		t.Fatalf("unexpected totals: %+v", list)
	}
	if len(list.People) != 1 || list.People[0].Net != 700 {
		t.Fatalf("unexpected people grouping: %+v", list.People)
	}

	// Partial payment on d1
	partial, err := svc.RecordPayment(ctx, testutil.UUID(1), d1.ID, dto.RecordDebtPaymentRequest{Amount: 400})
	if err != nil || partial.Status != model.DebtStatusPartial || partial.Remaining != 600 {
		t.Fatalf("partial payment failed: %+v, err=%v", partial, err)
	}

	// Write off remaining 600 on d1 as Expense
	writtenOff, err := svc.WriteOffAsExpense(ctx, testutil.UUID(1), d1.ID)
	if err != nil || writtenOff.Status != model.DebtStatusSettled || len(repo.expenses) != 1 {
		t.Fatalf("WriteOffAsExpense failed: %+v, err=%v, created=%d", writtenOff, err, len(repo.expenses))
	}
	if e := repo.expenses[0]; e.Amount != 600 || *e.CategoryID != testutil.UUID(5) || e.Note != "Write-off: Alex - Dinner" {
		t.Fatalf("unexpected write-off expense: %+v", e)
	}

	// A borrowed IOU can be counted as an expense too, once repaid
	repaid, err := svc.WriteOffAsExpense(ctx, testutil.UUID(1), d2.ID)
	if err != nil || repaid.Status != model.DebtStatusSettled || len(repo.expenses) != 2 {
		t.Fatalf("WriteOffAsExpense borrowed failed: %+v, err=%v, created=%d", repaid, err, len(repo.expenses))
	}
	if e := repo.expenses[1]; e.Type != model.TypeExpense || e.Amount != 300 || e.Note != "Repaid: alex - Taxi" {
		t.Fatalf("unexpected repaid expense: %+v", e)
	}

	// Neither a settled IOU nor another user's IOU adds an expense
	if _, err := svc.WriteOffAsExpense(ctx, testutil.UUID(1), d2.ID); !errors.Is(err, repository.ErrDebtAlreadySettled) {
		t.Fatalf("expected ErrDebtAlreadySettled, got %v", err)
	}
	if _, err := svc.WriteOffAsExpense(ctx, testutil.UUID(2), d1.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("IDOR write-off expected not found, got %v", err)
	}
	if len(repo.expenses) != 2 {
		t.Fatalf("expected 2 expenses, got %d", len(repo.expenses))
	}
}

func TestDebtService_GetAndUpdate(t *testing.T) {
	user := &model.User{ID: testutil.UUID(1), Timezone: "Asia/Taipei"}
	repo := &fakeDebtRepo{}
	svc := newDebtServiceWithDeps(repo, &fakeUserRepo{user: user}, nil)
	ctx := context.Background()

	created, err := svc.Create(ctx, testutil.UUID(1), dto.CreateDebtRequest{
		Direction:    model.DebtDirectionLent,
		Counterparty: "Alex",
		Amount:       1000,
		Date:         "2026-12-01",
		DueDate:      "2026-12-31",
		Note:         "Dinner",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if _, err := svc.RecordPayment(ctx, testutil.UUID(1), created.ID, dto.RecordDebtPaymentRequest{Amount: 400}); err != nil {
		t.Fatalf("RecordPayment failed: %v", err)
	}

	got, err := svc.Get(ctx, testutil.UUID(1), created.ID)
	if err != nil || got.Remaining != 600 || got.DueDate != "2026-12-31" {
		t.Fatalf("Get = %+v, err=%v", got, err)
	}

	// Editing fields keeps the payment and recomputes status; clearing the due date removes it.
	updated, err := svc.Update(ctx, testutil.UUID(1), created.ID, dto.UpdateDebtRequest{
		Direction:    model.DebtDirectionBorrowed,
		Counterparty: "  Alex   Chen ",
		Amount:       400,
		Date:         "2026-12-02",
		Note:         "Dinner + drinks",
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Direction != model.DebtDirectionBorrowed || updated.Counterparty != "Alex Chen" ||
		updated.Status != model.DebtStatusSettled || updated.Remaining != 0 || updated.DueDate != "" ||
		updated.Date != "2026-12-02" || updated.Note != "Dinner + drinks" {
		t.Fatalf("unexpected updated debt: %+v", updated)
	}

	// Raising the amount reopens it as partial.
	reopened, err := svc.Update(ctx, testutil.UUID(1), created.ID, dto.UpdateDebtRequest{
		Direction: model.DebtDirectionBorrowed, Counterparty: "Alex Chen", Amount: 500, Date: "2026-12-02",
	})
	if err != nil || reopened.Status != model.DebtStatusPartial || reopened.Remaining != 100 {
		t.Fatalf("reopen = %+v, err=%v", reopened, err)
	}

	cases := []struct {
		name string
		req  dto.UpdateDebtRequest
		want error
	}{
		{"below paid", dto.UpdateDebtRequest{Direction: "lent", Counterparty: "Alex", Amount: 399}, repository.ErrDebtAmountBelowPaid},
		{"bad direction", dto.UpdateDebtRequest{Direction: "gift", Counterparty: "Alex", Amount: 500}, ErrInvalidDebtDirection},
		{"blank person", dto.UpdateDebtRequest{Direction: "lent", Counterparty: "  ", Amount: 500}, ErrInvalidCounterparty},
		{"zero amount", dto.UpdateDebtRequest{Direction: "lent", Counterparty: "Alex", Amount: 0.001}, ErrInvalidDebtAmount},
		{"bad date", dto.UpdateDebtRequest{Direction: "lent", Counterparty: "Alex", Amount: 500, Date: "12/01/2026"}, ErrInvalidDate},
	}
	for _, tc := range cases {
		if _, err := svc.Update(ctx, testutil.UUID(1), created.ID, tc.req); !errors.Is(err, tc.want) {
			t.Errorf("%s: expected %v, got %v", tc.name, tc.want, err)
		}
	}

	// Another user can neither read nor edit it.
	if _, err := svc.Get(ctx, testutil.UUID(2), created.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("IDOR Get expected not found, got %v", err)
	}
	if _, err := svc.Update(ctx, testutil.UUID(2), created.ID, dto.UpdateDebtRequest{
		Direction: "lent", Counterparty: "Mallory", Amount: 500, Date: "2026-12-02",
	}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("IDOR Update expected not found, got %v", err)
	}
}
