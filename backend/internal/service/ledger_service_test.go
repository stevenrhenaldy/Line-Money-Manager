package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/gorm"
)

type fakeLedgerStore struct {
	ledgers map[uuid.UUID]*model.Ledger
	nextID  int
}

func newFakeLedgerStore(ledgers ...model.Ledger) *fakeLedgerStore {
	f := &fakeLedgerStore{ledgers: map[uuid.UUID]*model.Ledger{}, nextID: 100}
	for i := range ledgers {
		l := ledgers[i]
		f.ledgers[l.ID] = &l
	}
	return f
}

func (f *fakeLedgerStore) ListByUser(_ context.Context, userID uuid.UUID) ([]model.Ledger, error) {
	var out []model.Ledger
	for n := 0; n <= f.nextID; n++ {
		if l, ok := f.ledgers[testutil.UUID(n)]; ok && l.UserID == userID {
			out = append(out, *l)
		}
	}
	return out, nil
}

func (f *fakeLedgerStore) FindOwned(_ context.Context, userID, ledgerID uuid.UUID) (*model.Ledger, error) {
	l, ok := f.ledgers[ledgerID]
	if !ok || l.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *l
	return &cp, nil
}

func (f *fakeLedgerStore) CountByUser(_ context.Context, userID uuid.UUID) (int64, error) {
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
	ledger.ID = testutil.UUID(f.nextID)
	cp := *ledger
	f.ledgers[ledger.ID] = &cp
	return nil
}

func (f *fakeLedgerStore) UpdateOwned(ctx context.Context, userID, ledgerID uuid.UUID, u repository.LedgerUpdate) (*model.Ledger, error) {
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
	activated   uuid.UUID
	lineSet     uuid.UUID
	invalidated bool
}

func (f *fakeLedgerUsers) FindByID(_ context.Context, _ uuid.UUID) (*model.User, error) {
	return f.user, nil
}

func (f *fakeLedgerUsers) SetActiveLedger(_ context.Context, _, ledgerID uuid.UUID) error {
	f.activated = ledgerID
	f.user.ActiveLedgerID = &ledgerID
	return nil
}

func (f *fakeLedgerUsers) SetLineLedger(_ context.Context, _, ledgerID uuid.UUID) error {
	f.lineSet = ledgerID
	f.user.LineLedgerID = &ledgerID
	return nil
}

func (f *fakeLedgerUsers) Invalidate(_ context.Context, _ uuid.UUID) {
	f.invalidated = true
}

type fakeCurrencyFinder struct{}

func (fakeCurrencyFinder) FindCurrencyByID(_ context.Context, id uuid.UUID) (*model.Currency, error) {
	if id == testutil.UUID(1) || id == testutil.UUID(2) {
		return &model.Currency{ID: id}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func newLedgerTestService() (*LedgerService, *fakeLedgerStore, *fakeLedgerUsers) {
	twd, idr := testutil.UUID(1), testutil.UUID(2)
	store := newFakeLedgerStore(
		model.Ledger{ID: testutil.UUID(10), UserID: testutil.UUID(7), CurrencyID: &twd, Currency: &model.Currency{Code: "TWD", Symbol: "NT$"}},
		model.Ledger{ID: testutil.UUID(11), UserID: testutil.UUID(7), Name: "Bali trip", CurrencyID: &idr, Currency: &model.Currency{Code: "IDR", Symbol: "Rp"}},
		model.Ledger{ID: testutil.UUID(12), UserID: testutil.UUID(7), Name: "Old", CurrencyID: &idr, Archived: true},
		model.Ledger{ID: testutil.UUID(20), UserID: testutil.UUID(8), Name: "Someone else", CurrencyID: &twd},
	)
	users := &fakeLedgerUsers{user: &model.User{ID: testutil.UUID(7), ActiveLedgerID: ptrUUID(testutil.UUID(10)), LineLedgerID: ptrUUID(testutil.UUID(10))}}
	return newLedgerServiceWithDeps(store, users, fakeCurrencyFinder{}), store, users
}

func TestLedgerService_ListMarksActiveAndShowsCurrencyCodeForUnnamed(t *testing.T) {
	svc, _, _ := newLedgerTestService()
	resp, err := svc.List(context.Background(), testutil.UUID(7))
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

	item, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{Name: "  Japan   2027 ", CurrencyID: testutil.UUID(2)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if item.Name != "Japan 2027" || item.Active {
		t.Fatalf("created = %+v, want normalized name and not active", item)
	}
	if users.activated != testutil.UUID(0) {
		t.Fatal("Create must not switch the active ledger")
	}

	if _, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{Name: strings.Repeat("名", 65), CurrencyID: testutil.UUID(1)}); !errors.Is(err, ErrInvalidLedgerName) {
		t.Fatalf("long name: err = %v, want ErrInvalidLedgerName", err)
	}
	if _, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{Name: "x", CurrencyID: testutil.UUID(99)}); !errors.Is(err, ErrInvalidLedgerCurrency) {
		t.Fatalf("unknown currency: err = %v, want ErrInvalidLedgerCurrency", err)
	}

	for n, _ := store.CountByUser(ctx, testutil.UUID(7)); n < MaxLedgersPerUser; n, _ = store.CountByUser(ctx, testutil.UUID(7)) {
		if _, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{CurrencyID: testutil.UUID(1)}); err != nil {
			t.Fatalf("filling up: %v", err)
		}
	}
	if _, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{CurrencyID: testutil.UUID(1)}); !errors.Is(err, ErrLedgerLimitReached) {
		t.Fatalf("over limit: err = %v, want ErrLedgerLimitReached", err)
	}
}

func TestLedgerService_Update(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	if _, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(10), dto.UpdateLedgerRequest{CurrencyID: testutil.UUID(1), Archived: true}); !errors.Is(err, ErrCannotArchiveActiveLedger) {
		t.Fatalf("archive active: err = %v, want ErrCannotArchiveActiveLedger", err)
	}

	item, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(11), dto.UpdateLedgerRequest{Name: "Bali", CurrencyID: testutil.UUID(2), Archived: true})
	if err != nil || !item.Archived || item.Name != "Bali" {
		t.Fatalf("archive inactive: item = %+v, err = %v", item, err)
	}
	if users.invalidated {
		t.Fatal("editing an inactive ledger should not touch the cached profile")
	}

	if _, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(10), dto.UpdateLedgerRequest{Name: "Home", CurrencyID: testutil.UUID(1)}); err != nil {
		t.Fatalf("rename active: %v", err)
	}
	if !users.invalidated {
		t.Fatal("renaming the active ledger must invalidate the cached profile")
	}

	if _, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(20), dto.UpdateLedgerRequest{CurrencyID: testutil.UUID(1)}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}
}

func TestLedgerService_Activate(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	item, err := svc.Activate(ctx, testutil.UUID(7), testutil.UUID(11))
	if err != nil || !item.Active || users.activated != testutil.UUID(11) {
		t.Fatalf("activate: item = %+v, err = %v, activated = %d", item, err, users.activated)
	}
	if _, err := svc.Activate(ctx, testutil.UUID(7), testutil.UUID(12)); !errors.Is(err, ErrLedgerArchived) {
		t.Fatalf("archived: err = %v, want ErrLedgerArchived", err)
	}
	if _, err := svc.Activate(ctx, testutil.UUID(7), testutil.UUID(20)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}
	if users.activated != testutil.UUID(11) {
		t.Fatalf("failed activations changed the active ledger to %d", users.activated)
	}
}

func TestLedgerService_SetLineDefaultLeavesAppLedger(t *testing.T) {
	svc, _, users := newLedgerTestService()
	ctx := context.Background()

	item, err := svc.SetLineDefault(ctx, testutil.UUID(7), testutil.UUID(11))
	if err != nil || !item.LineDefault || item.Active {
		t.Fatalf("set LINE ledger: item = %+v, err = %v", item, err)
	}
	if users.lineSet != testutil.UUID(11) || users.activated != testutil.UUID(0) {
		t.Fatalf("LINE ledger = %d, app ledger changed to %d; want 11 and unchanged", users.lineSet, users.activated)
	}
	if _, err := svc.SetLineDefault(ctx, testutil.UUID(7), testutil.UUID(12)); !errors.Is(err, ErrLedgerArchived) {
		t.Fatalf("archived: err = %v, want ErrLedgerArchived", err)
	}
	if _, err := svc.SetLineDefault(ctx, testutil.UUID(7), testutil.UUID(20)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's ledger: err = %v, want not found", err)
	}

	resp, err := svc.List(ctx, testutil.UUID(7))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !resp.Ledgers[0].Active || resp.Ledgers[0].LineDefault || !resp.Ledgers[1].LineDefault {
		t.Fatalf("list = %+v, want app on 10 and LINE on 11", resp.Ledgers)
	}

	if _, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(11), dto.UpdateLedgerRequest{CurrencyID: testutil.UUID(2), Archived: true}); !errors.Is(err, ErrCannotArchiveLineLedger) {
		t.Fatalf("archive LINE ledger: err = %v, want ErrCannotArchiveLineLedger", err)
	}
}

func TestLedgerService_HideCents(t *testing.T) {
	svc, store, _ := newLedgerTestService()
	ctx := context.Background()
	usd := testutil.UUID(1)
	store.ledgers[testutil.UUID(10)].Currency.Decimals = 2
	store.ledgers[testutil.UUID(10)].CurrencyID = &usd

	item, err := svc.Update(ctx, testutil.UUID(7), testutil.UUID(10), dto.UpdateLedgerRequest{CurrencyID: testutil.UUID(1), HideCents: true})
	if err != nil || !item.HideCents || item.CurrencyDecimals != 0 {
		t.Fatalf("hide cents: item = %+v, err = %v; want hidden with 0 decimals", item, err)
	}
	item, err = svc.Update(ctx, testutil.UUID(7), testutil.UUID(10), dto.UpdateLedgerRequest{CurrencyID: testutil.UUID(1), HideCents: false})
	if err != nil || item.HideCents || item.CurrencyDecimals != 2 {
		t.Fatalf("show cents: item = %+v, err = %v; want 2 decimals again", item, err)
	}

	created, err := svc.Create(ctx, testutil.UUID(7), dto.CreateLedgerRequest{Name: "Trip", CurrencyID: testutil.UUID(2), HideCents: true})
	if err != nil || !created.HideCents {
		t.Fatalf("create with hidden cents: item = %+v, err = %v", created, err)
	}
}
