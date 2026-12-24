//go:build integration

package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

type splitBody = map[string]any

func splitWith(names ...string) splitBody {
	people := make([]splitBody, 0, len(names))
	for _, name := range names {
		people = append(people, splitBody{"name": name})
	}
	return splitBody{"people": people}
}

func (e *undoEnv) splitDebts(token string, ids ...uuid.UUID) []dto.DebtItem {
	e.t.Helper()
	var resp dto.SplitDebtsResponse
	e.call(http.MethodPost, "/debts/split/lookup", token, splitBody{"transaction_ids": ids}, http.StatusOK, &resp)
	return resp.Debts
}

func TestSplitSavedTransaction(t *testing.T) {
	e := newUndoEnv(t)
	dinner := e.add("Dinner", 1200, &e.food, true)
	path := "/transactions/" + dinner.String() + "/split"

	e.call(http.MethodPost, path, e.strangerJWT, splitWith("Alex"), http.StatusNotFound, nil)
	e.call(http.MethodPost, path, e.ownerJWT, splitWith(), http.StatusBadRequest, nil)
	e.expect(1200)

	var split dto.SplitBillResponse
	e.call(http.MethodPost, path, e.ownerJWT, splitWith("Alex", "Budi"), http.StatusCreated, &split)
	if split.Total != 1200 || split.YourShare != 400 || len(split.Debts) != 2 || split.Debts[0].Amount != 400 || split.Debts[0].Note != "Dinner" {
		t.Fatalf("unexpected split: %+v", split)
	}
	// The same expense now holds the user's share: the bill is not counted twice.
	e.expect(400)

	e.call(http.MethodPost, path, e.ownerJWT, splitWith("Citra"), http.StatusBadRequest, nil)
	if got := e.splitDebts(e.strangerJWT, dinner); len(got) != 0 {
		t.Fatalf("a stranger can see %d IOUs", len(got))
	}
	if got := e.splitDebts(e.ownerJWT, dinner); len(got) != 2 || got[0].TransactionID == nil || *got[0].TransactionID != dinner {
		t.Fatalf("unexpected IOUs of the split: %+v", got)
	}

	// Taking it back restores the full amount and removes the IOUs, once and for the owner only.
	e.call(http.MethodDelete, path, e.strangerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodDelete, path, e.ownerJWT, nil, http.StatusOK, nil)
	e.expect(1200)
	if got := e.splitDebts(e.ownerJWT, dinner); len(got) != 0 {
		t.Fatalf("taking the split back left %d IOUs", len(got))
	}
	e.call(http.MethodDelete, path, e.ownerJWT, nil, http.StatusNotFound, nil)
	// The Undo button of a split in the LINE chat still works later. It must not delete an expense
	// that is no longer split.
	e.call(http.MethodDelete, "/debts/split/"+dinner.String(), e.ownerJWT, nil, http.StatusNotFound, nil)
	e.expect(1200)

	// Undoing a whole split moves it to Trash, and restoring it brings back the IOUs too.
	e.call(http.MethodPost, path, e.ownerJWT, splitWith("Alex", "Budi"), http.StatusCreated, nil)
	e.call(http.MethodDelete, "/debts/split/"+dinner.String(), e.ownerJWT, nil, http.StatusOK, nil)
	e.expect(0)
	if trash := e.listTrash(); len(trash.Items) != 1 || trash.Items[0].DebtCount != 2 {
		t.Fatalf("unexpected trash after undoing a split: %+v", trash)
	}
	e.call(http.MethodPost, "/transactions/trash/restore", e.ownerJWT, dto.RestoreTransactionsRequest{IDs: []uuid.UUID{dinner}}, http.StatusOK, nil)
	e.expect(400)
	e.call(http.MethodDelete, path, e.ownerJWT, nil, http.StatusOK, nil)
	e.expect(1200)

	// Once someone has paid, it refuses and changes nothing.
	e.call(http.MethodPost, path, e.ownerJWT, splitWith("Alex", "Budi"), http.StatusCreated, &split)
	e.call(http.MethodPost, "/debts/"+split.Debts[0].ID.String()+"/payments", e.ownerJWT, splitBody{"amount": 100}, http.StatusOK, nil)
	e.call(http.MethodDelete, path, e.ownerJWT, nil, http.StatusBadRequest, nil)
	e.expect(400)

	// Only expenses can be split.
	if err := e.db.Model(&model.Transaction{}).Where("id = ?", dinner).Update("type", model.TypeIncome).Error; err != nil {
		t.Fatal(err)
	}
	e.call(http.MethodPost, path, e.ownerJWT, splitWith("Citra"), http.StatusBadRequest, nil)
}

func TestTrashSplitWithChosenDebts(t *testing.T) {
	e := newUndoEnv(t)
	ctx := context.Background()
	dinner := e.add("Dinner", 1200, &e.food, true)
	taxi := e.add("Taxi", 600, &e.travel, true)
	var split, other dto.SplitBillResponse
	e.call(http.MethodPost, "/transactions/"+dinner.String()+"/split", e.ownerJWT, splitWith("Alex", "Budi"), http.StatusCreated, &split)
	e.call(http.MethodPost, "/transactions/"+taxi.String()+"/split", e.ownerJWT, splitWith("Citra"), http.StatusCreated, &other)
	alex, budi, citra := split.Debts[0].ID, split.Debts[1].ID, other.Debts[0].ID

	open := func() map[uuid.UUID]bool {
		t.Helper()
		var list dto.DebtListResponse
		e.call(http.MethodGet, "/debts", e.ownerJWT, nil, http.StatusOK, &list)
		ids := map[uuid.UUID]bool{}
		for _, debt := range list.Debts {
			ids[debt.ID] = true
		}
		return ids
	}
	remove := func(token string, debts ...uuid.UUID) dto.BulkActionResponse {
		t.Helper()
		var resp dto.BulkActionResponse
		e.call(http.MethodPost, "/transactions/bulk-delete", token,
			dto.BulkDeleteRequest{IDs: []uuid.UUID{dinner}, DebtIDs: debts}, http.StatusOK, &resp)
		return resp
	}

	// A stranger's request reaches neither the expense nor the IOUs.
	if got := remove(e.strangerJWT, alex); got.Affected != 0 || len(open()) != 3 {
		t.Fatalf("a stranger deleted something: %+v", got)
	}

	// Only the ticked IOU of this split goes; Citra's belongs to another expense and stays.
	remove(e.ownerJWT, alex, citra)
	if got := open(); got[alex] || !got[budi] || !got[citra] {
		t.Fatalf("unexpected IOUs after deleting: %v", got)
	}
	trash := e.listTrash()
	if len(trash.Items) != 1 || trash.Items[0].DebtCount != 1 {
		t.Fatalf("unexpected trash: %+v", trash)
	}
	// An IOU in Trash cannot be opened, paid or deleted by itself.
	e.call(http.MethodGet, "/debts/"+alex.String(), e.ownerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodPost, "/debts/"+alex.String()+"/payments", e.ownerJWT, splitBody{"settle_all": true}, http.StatusNotFound, nil)
	e.call(http.MethodDelete, "/debts/"+alex.String(), e.ownerJWT, nil, http.StatusNotFound, nil)

	restore := dto.RestoreTransactionsRequest{IDs: []uuid.UUID{dinner}}
	e.call(http.MethodPost, "/transactions/trash/restore", e.ownerJWT, restore, http.StatusOK, nil)
	if got := open(); len(got) != 3 {
		t.Fatalf("restoring brought back %d of 3 IOUs", len(got))
	}

	// After 30 days the trashed IOU goes for good with its expense, and the one that stayed is kept.
	remove(e.ownerJWT, alex)
	if _, err := e.trash.PurgeExpired(ctx, time.Now().Add(service.TransactionTrashRetention+time.Hour)); err != nil {
		t.Fatal(err)
	}
	var left int64
	if err := e.db.Unscoped().Model(&model.Debt{}).Where("id IN ?", []uuid.UUID{alex, budi, citra}).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if got := open(); left != 2 || !got[budi] || !got[citra] {
		t.Fatalf("after the cleanup %d IOUs are left: %v", left, got)
	}
}
