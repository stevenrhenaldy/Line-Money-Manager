package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/money"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"gorm.io/gorm"
)

type fakeDebtRepo struct {
	debts  map[uint64]*model.Debt
	nextID uint64
}

func (f *fakeDebtRepo) ListByUser(_ context.Context, userID uint64, status string) ([]model.Debt, error) {
	var out []model.Debt
	for _, d := range f.debts {
		if d.UserID != userID {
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

func (f *fakeDebtRepo) FindByIDAndUser(_ context.Context, id, userID uint64) (*model.Debt, error) {
	d, ok := f.debts[id]
	if !ok || d.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *d
	return &cp, nil
}

func (f *fakeDebtRepo) FindOpenByCounterparty(_ context.Context, userID uint64, key string) ([]model.Debt, error) {
	var out []model.Debt
	for _, d := range f.debts {
		if d.UserID == userID && d.CounterpartyKey == key && d.Status != model.DebtStatusSettled {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (f *fakeDebtRepo) Create(_ context.Context, debt *model.Debt) error {
	if f.debts == nil {
		f.debts = make(map[uint64]*model.Debt)
	}
	f.nextID++
	debt.ID = f.nextID
	cp := *debt
	f.debts[debt.ID] = &cp
	return nil
}

func (f *fakeDebtRepo) RecordPayment(_ context.Context, userID, debtID uint64, amount float64, settleAll bool, date time.Time, note string) (*model.Debt, float64, error) {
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
		ID:     uint64(len(d.Payments) + 1),
		DebtID: d.ID,
		UserID: userID,
		Amount: applied,
		Date:   date,
		Note:   note,
	})
	cp := *d
	return &cp, applied, nil
}

func (f *fakeDebtRepo) DeleteByIDAndUser(_ context.Context, id, userID uint64) (int64, error) {
	d, ok := f.debts[id]
	if !ok || d.UserID != userID {
		return 0, nil
	}
	delete(f.debts, id)
	return 1, nil
}

type fakeDebtTxWriter struct {
	created []*model.Transaction
}

func (f *fakeDebtTxWriter) Create(_ context.Context, tx *model.Transaction) error {
	f.created = append(f.created, tx)
	return nil
}

func TestDebtService_LifecycleAndWriteOff(t *testing.T) {
	user := &model.User{
		ID:       1,
		Timezone: "Asia/Taipei",
		Currency: &model.Currency{Code: "TWD", Symbol: "NT$", Decimals: 0},
	}
	repo := &fakeDebtRepo{}
	txWriter := &fakeDebtTxWriter{}
	catLister := &fakeInvoiceCategoryLister{
		cats: []model.Category{
			{ID: 1, Type: model.TypeExpense, Name: "food"},
			{ID: 5, Type: model.TypeExpense, Name: "other expense"},
		},
	}
	svc := newDebtServiceWithDeps(repo, &fakeUserRepo{user: user}, txWriter, catLister)
	ctx := context.Background()

	d1, err := svc.Create(ctx, 1, dto.CreateDebtRequest{
		Direction:    model.DebtDirectionLent,
		Counterparty: "Alex",
		Amount:       1000,
		Note:         "Dinner",
	})
	if err != nil {
		t.Fatalf("Create lent failed: %v", err)
	}
	d2, err := svc.Create(ctx, 1, dto.CreateDebtRequest{
		Direction:    model.DebtDirectionBorrowed,
		Counterparty: "alex",
		Amount:       300,
		Note:         "Taxi",
	})
	if err != nil {
		t.Fatalf("Create borrowed failed: %v", err)
	}

	list, err := svc.List(ctx, 1, "")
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
	partial, err := svc.RecordPayment(ctx, 1, d1.ID, dto.RecordDebtPaymentRequest{Amount: 400})
	if err != nil || partial.Status != model.DebtStatusPartial || partial.Remaining != 600 {
		t.Fatalf("partial payment failed: %+v, err=%v", partial, err)
	}

	// Write off remaining 600 on d1 as Expense
	writtenOff, err := svc.WriteOffAsExpense(ctx, 1, d1.ID)
	if err != nil || writtenOff.Status != model.DebtStatusSettled || len(txWriter.created) != 1 {
		t.Fatalf("WriteOffAsExpense failed: %+v, err=%v, created=%d", writtenOff, err, len(txWriter.created))
	}
	if txWriter.created[0].Amount != 600 || *txWriter.created[0].CategoryID != 5 {
		t.Fatalf("unexpected write-off tx: %+v", txWriter.created[0])
	}

	// Cannot write off a borrowed IOU
	if _, err := svc.WriteOffAsExpense(ctx, 1, d2.ID); !errors.Is(err, ErrDebtNotLent) {
		t.Fatalf("expected ErrDebtNotLent, got %v", err)
	}
}
