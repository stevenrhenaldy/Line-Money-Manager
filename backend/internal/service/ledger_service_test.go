package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"gorm.io/gorm"
)

type fakeLedgerStore struct {
	ledgers map[uint64]*model.Ledger
	nextID  uint64
}

func newFakeLedgerStore(ledgers ...model.Ledger) *fakeLedgerStore {
	f := &fakeLedgerStore{ledgers: map[uint64]*model.Ledger{}, nextID: 100}
	for i := range ledgers {
		l := ledgers[i]
		f.ledgers[l.ID] = &l
	}
	return f
}

func (f *fakeLedgerStore) ListByUser(_ context.Context, userID uint64) ([]model.Ledger, error) {
	var out []model.Ledger
	for id := uint64(0); id <= f.nextID; id++ {
		if l, ok := f.ledgers[id]; ok && l.UserID == userID {
			out = append(out, *l)
		}
	}
	return out, nil
}

func (f *fakeLedgerStore) FindOwned(_ context.Context, userID, ledgerID uint64) (*model.Ledger, error) {
	l, ok := f.ledgers[ledgerID]
	if !ok || l.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *l
	return &cp, nil
}

func (f *fakeLedgerStore) CountByUser(_ context.Context, userID uint64) (int64, error) {
	var n int64
	for _, l := range f.ledgers {
		if l.UserID == userID {
			n++
		}
	}
	return n, nil
}

func (f *fakeLedgerStore) Create(_ context.Context, ledger *model.Ledger) error {
	f.nextID++
	ledger.ID = f.nextID
	cp := *ledger
	f.ledgers[ledger.ID] = &cp
	return nil
}

func (f *fakeLedgerStore) UpdateOwned(ctx context.Context, userID, ledgerID uint64, u repository.LedgerUpdate) (*model.Ledger, error) {
	l, ok := f.ledgers[ledgerID]
	if !ok || l.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	currencyID := u.CurrencyID
	l.Name, l.CurrencyID, l.Archived, l.HideCents = u.Name, &currencyID, u.Archived, u.HideCents
	return f.FindOwned(ctx, userID, ledgerID)
}

type fakeLedgerUsers struct {
	user        *model.User
	activated   uint64
	lineSet     uint64
	invalidated bool
}

func (f *fakeLedgerUsers) FindByID(_ context.Context, _ uint64) (*model.User, error) {
	return f.user, nil
}

func (f *fakeLedgerUsers) SetActiveLedger(_ context.Context, _, ledgerID uint64) error {
	f.activated = ledgerID
	f.user.ActiveLedgerID = &ledgerID
	return nil
}

func (f *fakeLedgerUsers) SetLineLedger(_ context.Context, _, ledgerID uint64) error {
	f.lineSet = ledgerID
	f.user.LineLedgerID = &ledgerID
	return nil
}

func (f *fakeLedgerUsers) Invalidate(_ context.Context, _ uint64) {
	f.invalidated = true
}

type fakeCurrencyFinder struct{}

func (fakeCurrencyFinder) FindCurrencyByID(_ context.Context, id uint64) (*model.Currency, error) {
	if id == 1 || id == 2 {
		return &model.Currency{ID: id}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func newLedgerTestService() (*LedgerService, *fakeLedgerStore, *fakeLedgerUsers) {
	twd, idr := uint64(1), uint64(2)
	store := newFakeLedgerStore(
		model.Ledger{ID: 10, UserID: 7, CurrencyID: &twd, Currency: &model.Currency{Code: "TWD", Symbol: "NT$"}},
		model.Ledger{ID: 11, UserID: 7, Name: "Bali trip", CurrencyID: &idr, Currency: &model.Currency{Code: "IDR", Symbol: "Rp"}},
		model.Ledger{ID: 12, UserID: 7, Name: "Old", CurrencyID: &idr, Archived: true},
		model.Ledger{ID: 20, UserID: 8, Name: "Someone else", CurrencyID: &twd},
	)
	users := &fakeLedgerUsers{user: &model.User{ID: 7, ActiveLedgerID: ptrUint64(10), LineLedgerID: ptrUint64(10)}}
	return newLedgerServiceWithDeps(store, users, fakeCurrencyFinder{}), store, users
}

func TestLedgerService_ListMarksActiveAndShowsCurrencyCodeForUnnamed(t *testing.T) {
	svc, _, _ := newLedgerTestService()
	resp, err := svc.List(context.Background(), 7)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Ledgers) != 3 {
		t.Fatalf("got %d ledgers, want the user's 3 (never another user's)", len(resp.Ledgers))
	}
	first := resp.Ledgers[0]
	if !first.Active || first.DisplayName != "TWD" || first.CurrencySymbol != "NT$" {
		t.Fatalf("default ledger = %+v, want active and named after its currency", first)
	}
	if resp.Ledgers[1].Active || resp.Ledgers[1].DisplayName != "Bali trip" {
		t.Fatalf("second ledger = %+v", resp.Ledgers[1])
	}
}

func TestLedgerService_CreateValidates(t *testing.T) {
	svc, store, users := newLedgerTestService()
	ctx := context.Background()

	item, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{Name: "  Japan   2027 ", CurrencyID: 2})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if item.Name != "Japan 2027" || item.Active {
		t.Fatalf("created = %+v, want normalized name and not active", item)
	}
	if users.activated != 0 {
		t.Fatal("Create must not switch the active ledger")
	}

	if _, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{Name: strings.Repeat("名", 65), CurrencyID: 1}); !errors.Is(err, ErrInvalidLedgerName) {
		t.Fatalf("long name: err = %v, want ErrInvalidLedgerName", err)
	}
	if _, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{Name: "x", CurrencyID: 99}); !errors.Is(err, ErrInvalidLedgerCurrency) {
		t.Fatalf("unknown currency: err = %v, want ErrInvalidLedgerCurrency", err)
	}

	for n, _ := store.CountByUser(ctx, 7); n < MaxLedgersPerUser; n, _ = store.CountByUser(ctx, 7) {
		if _, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{CurrencyID: 1}); err != nil {
			t.Fatalf("filling up: %v", err)
		}
	}
	if _, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{CurrencyID: 1}); !errors.Is(err, ErrLedgerLimitReached) {
		t.Fatalf("over limit: err = %v, want ErrLedgerLimitReached", err)
	}
}

func TestLedgerService_Update(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	if _, err := svc.Update(ctx, 7, 10, dto.UpdateLedgerRequest{CurrencyID: 1, Archived: true}); !errors.Is(err, ErrCannotArchiveActiveLedger) {
		t.Fatalf("archive active: err = %v, want ErrCannotArchiveActiveLedger", err)
	}

	item, err := svc.Update(ctx, 7, 11, dto.UpdateLedgerRequest{Name: "Bali", CurrencyID: 2, Archived: true})
	if err != nil || !item.Archived || item.Name != "Bali" {
		t.Fatalf("archive inactive: item = %+v, err = %v", item, err)
	}
	if users.invalidated {
		t.Fatal("editing an inactive ledger should not touch the cached profile")
	}

	if _, err := svc.Update(ctx, 7, 10, dto.UpdateLedgerRequest{Name: "Home", CurrencyID: 1}); err != nil {
		t.Fatalf("rename active: %v", err)
	}
	if !users.invalidated {
		t.Fatal("renaming the active ledger must invalidate the cached profile")
	}

	if _, err := svc.Update(ctx, 7, 20, dto.UpdateLedgerRequest{CurrencyID: 1}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}
}

func TestLedgerService_Activate(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	item, err := svc.Activate(ctx, 7, 11)
	if err != nil || !item.Active || users.activated != 11 {
		t.Fatalf("activate: item = %+v, err = %v, activated = %d", item, err, users.activated)
	}
	if _, err := svc.Activate(ctx, 7, 12); !errors.Is(err, ErrLedgerArchived) {
		t.Fatalf("archived: err = %v, want ErrLedgerArchived", err)
	}
	if _, err := svc.Activate(ctx, 7, 20); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}
	if users.activated != 11 {
		t.Fatalf("failed activations changed the active ledger to %d", users.activated)
	}
}

func TestLedgerService_SetLineDefaultLeavesAppLedger(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	item, err := svc.SetLineDefault(ctx, 7, 11)
	if err != nil || !item.LineDefault || item.Active {
		t.Fatalf("set LINE ledger: item = %+v, err = %v", item, err)
	}
	if users.lineSet != 11 || users.activated != 0 {
		t.Fatalf("LINE ledger = %d, app ledger changed to %d; want 11 and unchanged", users.lineSet, users.activated)
	}
	if _, err := svc.SetLineDefault(ctx, 7, 12); !errors.Is(err, ErrLedgerArchived) {
		t.Fatalf("archived: err = %v, want ErrLedgerArchived", err)
	}
	if _, err := svc.SetLineDefault(ctx, 7, 20); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}

	resp, err := svc.List(ctx, 7)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !resp.Ledgers[0].Active || resp.Ledgers[0].LineDefault || !resp.Ledgers[1].LineDefault {
		t.Fatalf("list = %+v, want app on 10 and LINE on 11", resp.Ledgers)
	}

	if _, err := svc.Update(ctx, 7, 11, dto.UpdateLedgerRequest{CurrencyID: 2, Archived: true}); !errors.Is(err, ErrCannotArchiveLineLedger) {
		t.Fatalf("archive LINE ledger: err = %v, want ErrCannotArchiveLineLedger", err)
	}
}

func TestLedgerService_HideCents(t *testing.T) {
	svc, store, _ := newLedgerTestService()
	ctx := context.Background()
	usd := uint64(1)
	store.ledgers[10].Currency.Decimals = 2
	store.ledgers[10].CurrencyID = &usd

	item, err := svc.Update(ctx, 7, 10, dto.UpdateLedgerRequest{CurrencyID: 1, HideCents: true})
	if err != nil || !item.HideCents || item.CurrencyDecimals != 0 {
		t.Fatalf("hide cents: item = %+v, err = %v; want hidden with 0 decimals", item, err)
	}
	item, err = svc.Update(ctx, 7, 10, dto.UpdateLedgerRequest{CurrencyID: 1, HideCents: false})
	if err != nil || item.HideCents || item.CurrencyDecimals != 2 {
		t.Fatalf("show cents: item = %+v, err = %v; want 2 decimals again", item, err)
	}

	created, err := svc.Create(ctx, 7, dto.CreateLedgerRequest{Name: "Trip", CurrencyID: 2, HideCents: true})
	if err != nil || !created.HideCents {
		t.Fatalf("create with hidden cents: item = %+v, err = %v", created, err)
	}
}
