//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

func TestSplitBill(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()
	if err := seeders.SeedAll(db); err != nil {
		t.Fatal(err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	router := routes.NewRouter(routes.Dependencies{
		Config: cfg, DB: db, Cache: cache, UserChecker: userRepo,
		AuthCtrl:    controller.NewAuthController(cfg, service.NewAuthService(cfg, userRepo), userRepo, refRepo),
		TxCtrl:      controller.NewTransactionController(service.NewTransactionService(txRepo, userRepo)),
		CatCtrl:     controller.NewCategoryController(service.NewCategoryService(refRepo)),
		ExportCtrl:  controller.NewExportController(service.NewExportService(nil, txRepo, userRepo)),
		WebhookCtrl: controller.NewWebhookController(cfg, nil),
		DebtCtrl:    controller.NewDebtController(service.NewDebtService(repository.NewDebtRepository(db), userRepo, refRepo)),
	})

	owner, err := userRepo.CreateOrGetByLineID(ctx, "U_split_1", "Owner", "")
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := userRepo.CreateOrGetByLineID(ctx, "U_split_2", "Stranger", "")
	if err != nil {
		t.Fatal(err)
	}
	ownerJWT := mintTestJWT(t, cfg.JWTSecret, owner)
	strangerJWT := mintTestJWT(t, cfg.JWTSecret, stranger)

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		rec := doJSONRequest(t, router, method, path, token, body)
		if rec.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	type person = map[string]any
	split := func(people ...person) dto.SplitBillResponse {
		t.Helper()
		var out dto.SplitBillResponse
		body := map[string]any{"total": 1200, "people": people, "note": "dinner"}
		if err := json.Unmarshal(call(http.MethodPost, "/api/v1/debts/split", ownerJWT, body, http.StatusCreated), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	count := func(m any) int64 {
		t.Helper()
		var n int64
		if err := db.Model(m).Where("user_id = ?", owner.ID).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	undo := func(id uuid.UUID) string { return "/api/v1/debts/split/" + id.String() }

	// Undo removes everything, for the owner only and only once.
	first := split(person{"name": "Alex"}, person{"name": "Budi"})
	if first.YourShare != 400 || len(first.Debts) != 2 || first.Debts[1].Amount != 400 {
		t.Fatalf("unexpected split: %+v", first)
	}
	call(http.MethodDelete, undo(first.TransactionID), strangerJWT, nil, http.StatusNotFound)
	call(http.MethodDelete, undo(first.TransactionID), ownerJWT, nil, http.StatusOK)
	call(http.MethodDelete, undo(first.TransactionID), ownerJWT, nil, http.StatusNotFound)
	if tx, debts := count(&model.Transaction{}), count(&model.Debt{}); tx != 0 || debts != 0 {
		t.Fatalf("undo left %d transactions and %d IOUs", tx, debts)
	}

	// Once someone has paid, Undo refuses and keeps everything.
	paid := split(person{"name": "Alex", "amount": 300}, person{"name": "Budi"})
	if paid.YourShare != 450 || paid.Debts[0].Amount != 300 || paid.Debts[1].Amount != 450 {
		t.Fatalf("unexpected split with an amount: %+v", paid)
	}
	call(http.MethodPost, "/api/v1/debts/"+paid.Debts[0].ID.String()+"/payments", ownerJWT, map[string]any{"amount": 100}, http.StatusOK)
	call(http.MethodDelete, undo(paid.TransactionID), ownerJWT, nil, http.StatusBadRequest)
	if tx, debts := count(&model.Transaction{}), count(&model.Debt{}); tx != 1 || debts != 2 {
		t.Fatalf("a refused undo left %d transactions and %d IOUs", tx, debts)
	}

	// Deleting only the expense keeps what the others owe.
	call(http.MethodDelete, "/api/v1/transactions/"+paid.TransactionID.String(), ownerJWT, nil, http.StatusOK)
	if debts := count(&model.Debt{}); debts != 2 {
		t.Fatalf("deleting the expense left %d IOUs, want 2", debts)
	}

	call(http.MethodPost, "/api/v1/debts/split", ownerJWT, map[string]any{"total": 1200, "people": []person{}}, http.StatusBadRequest)
	for _, amount := range []float64{-5, 0, 1200} {
		body := map[string]any{"total": 1200, "people": []person{{"name": "Alex", "amount": amount}}}
		call(http.MethodPost, "/api/v1/debts/split", ownerJWT, body, http.StatusBadRequest)
	}
}
