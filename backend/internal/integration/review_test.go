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

func TestReviewAndSafeToSpend(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()
	if err := seeders.SeedAll(db); err != nil {
		t.Fatal(err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	recurringRepo := repository.NewRecurringRepository(db)
	rules := service.NewMerchantRuleService(repository.NewMerchantRuleRepository(db), refRepo)
	budgetSvc := service.NewBudgetService(repository.NewBudgetRepository(db), txRepo, userRepo, refRepo)
	budgetSvc.SetRecurringLister(recurringRepo)
	router := routes.NewRouter(routes.Dependencies{
		Config: cfg, DB: db, Cache: cache, UserChecker: userRepo,
		AuthCtrl:    controller.NewAuthController(cfg, service.NewAuthService(cfg, userRepo), userRepo, refRepo),
		TxCtrl:      controller.NewTransactionController(service.NewTransactionService(txRepo, userRepo)),
		CatCtrl:     controller.NewCategoryController(service.NewCategoryService(refRepo)),
		ExportCtrl:  controller.NewExportController(service.NewExportService(nil, txRepo, userRepo)),
		WebhookCtrl: controller.NewWebhookController(cfg, nil),
		BudgetCtrl:  controller.NewBudgetController(budgetSvc),
		ReviewCtrl:  controller.NewReviewController(service.NewReviewService(txRepo, userRepo, refRepo, rules, nil)),
	})

	owner, err := userRepo.CreateOrGetByLineID(ctx, "U_review_1", "Owner", "")
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := userRepo.CreateOrGetByLineID(ctx, "U_review_2", "Stranger", "")
	if err != nil {
		t.Fatal(err)
	}
	ownerJWT := mintTestJWT(t, cfg.JWTSecret, owner)
	strangerJWT := mintTestJWT(t, cfg.JWTSecret, stranger)

	call := func(method, path, token string, body, out any) int {
		t.Helper()
		rec := doJSONRequest(t, router, method, path, token, body)
		if out != nil {
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s = %d: %s", method, path, rec.Code, rec.Body.String())
			}
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code
	}
	const reviewPath = "/api/v1/transactions/review"
	list := func(token string) dto.ReviewResponse {
		t.Helper()
		var resp dto.ReviewResponse
		call(http.MethodGet, reviewPath, token, nil, &resp)
		return resp
	}

	expense := model.TypeExpense
	categories, err := refRepo.ListCategoriesForUser(ctx, owner.ID, &expense)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]uuid.UUID{}
	for _, cat := range categories {
		byName[cat.Name] = cat.ID
	}
	other, food := byName["other expense"], byName["food"]
	if other == uuid.Nil || food == uuid.Nil {
		t.Fatalf("missing categories: %v", byName)
	}

	today := owner.Now()
	add := func(note string, category uuid.UUID, reviewed bool) {
		t.Helper()
		tx := &model.Transaction{
			UserID: owner.ID, LedgerID: owner.LedgerID(), Type: model.TypeExpense, CategoryID: &category,
			Amount: 100, Date: &today, Note: note, Reviewed: reviewed, Step: model.StepCompleteQuick,
		}
		if err := txRepo.Create(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	add("大樹藥局股份有限公司台北分公司 - 商品", other, false)
	add("大樹藥局股份有限公司新竹分公司 - 商品", other, false)
	add("", other, false)
	add("Chosen by hand", other, true)
	add("Lunch", food, false)

	before := list(ownerJWT)
	if before.Count != 3 || len(before.Groups) != 2 || before.OtherCategoryID != other {
		t.Fatalf("unexpected review list: %+v", before)
	}
	if got := list(strangerJWT); got.Count != 0 {
		t.Fatalf("a stranger sees someone else's expenses: %+v", got)
	}
	pharmacy, unnamed := before.Groups[0], before.Groups[1]

	// Someone else's ids change nothing.
	var applied dto.ApplyReviewResponse
	call(http.MethodPost, reviewPath, strangerJWT, dto.ApplyReviewRequest{IDs: pharmacy.IDs, CategoryID: food}, &applied)
	if applied.Affected != 0 || applied.Undo.Merchant != "" || list(ownerJWT).Count != 3 {
		t.Fatalf("a stranger changed someone else's expenses: %+v", applied)
	}

	// Choosing a category files both branches, is learned for the company, and can be undone.
	call(http.MethodPost, reviewPath, ownerJWT, dto.ApplyReviewRequest{IDs: pharmacy.IDs, CategoryID: food}, &applied)
	if applied.Affected != 2 || applied.Undo.Merchant != "大樹藥局股份有限公司" {
		t.Fatalf("unexpected result: %+v", applied)
	}
	if learned, err := rules.ListLookups(ctx, owner.ID); err != nil || len(learned) != 1 || learned[0].CategoryID != food {
		t.Fatalf("learned = %+v, err = %v", learned, err)
	}
	if got := list(ownerJWT); got.Count != 1 {
		t.Fatalf("expected one expense left, got %+v", got)
	}
	if code := call(http.MethodPost, reviewPath+"/undo", ownerJWT, applied.Undo, nil); code != http.StatusOK {
		t.Fatalf("undo = %d", code)
	}
	if learned, err := rules.ListLookups(ctx, owner.ID); err != nil || len(learned) != 0 {
		t.Fatalf("the store was not forgotten: %+v, err = %v", learned, err)
	}
	if got := list(ownerJWT); got.Count != 3 {
		t.Fatalf("undo should bring everything back, got %+v", got)
	}

	// "Keep as Other" also holds for purchases that arrive later.
	call(http.MethodPost, reviewPath, ownerJWT, dto.ApplyReviewRequest{IDs: pharmacy.IDs, CategoryID: other}, &applied)
	call(http.MethodPost, reviewPath, ownerJWT, dto.ApplyReviewRequest{IDs: unnamed.IDs, CategoryID: other}, &applied)
	add("大樹藥局股份有限公司桃園分公司 - 商品", other, false)
	if got := list(ownerJWT); got.Count != 0 {
		t.Fatalf("kept expenses came back: %+v", got)
	}

	// Safe to spend: 6 expenses of 100 are spent, and nothing is due.
	overall := map[string]any{"category_id": nil, "amount": 10000}
	if code := call(http.MethodPut, "/api/v1/budgets", ownerJWT, overall, nil); code >= 300 {
		t.Fatalf("PUT budget = %d", code)
	}
	var status dto.BudgetStatusResponse
	call(http.MethodGet, "/api/v1/budgets", ownerJWT, nil, &status)
	if status.SafeToSpend == nil || status.SafeToSpend.Amount != 9400 || status.SafeToSpend.DaysLeft < 1 {
		t.Fatalf("unexpected safe to spend: %+v", status.SafeToSpend)
	}
	status = dto.BudgetStatusResponse{}
	call(http.MethodGet, "/api/v1/budgets?year=2020&month=1", ownerJWT, nil, &status)
	if status.SafeToSpend != nil {
		t.Fatalf("a past month has nothing to spend: %+v", status.SafeToSpend)
	}
}
