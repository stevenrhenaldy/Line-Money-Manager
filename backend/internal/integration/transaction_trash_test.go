//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/photostore"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

// undoEnv is a server with one user and another who must never reach the first one's data.
type undoEnv struct {
	t            *testing.T
	db           *gorm.DB
	router       http.Handler
	txRepo       *repository.TransactionRepository
	trash        *service.TransactionTrashService
	rules        *service.MerchantRuleService
	owner        *model.User
	ownerJWT     string
	strangerJWT  string
	food, travel uuid.UUID
	photos       *service.PhotoService
	photoDir     string
}

func newUndoEnv(t *testing.T) *undoEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()
	if err := seeders.SeedAll(db); err != nil {
		t.Fatal(err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	rules := service.NewMerchantRuleService(repository.NewMerchantRuleRepository(db), refRepo)
	txSvc := service.NewTransactionService(txRepo, userRepo)
	txSvc.SetCategoryFinder(refRepo)
	txSvc.SetMerchantRuleService(rules)
	trash := service.NewTransactionTrashService(txRepo, userRepo, nil)
	cfg.PhotoDir = t.TempDir()
	store, err := photostore.Open(cfg.PhotoDir)
	if err != nil {
		t.Fatal(err)
	}
	photoRepo := repository.NewPhotoRepository(db)
	photos := service.NewPhotoService(photoRepo, store, keepAsIs{})
	txSvc.SetPhotoFinder(photoRepo)
	trash.SetPhotoRemover(photos.DeleteFiles)
	authSvc := service.NewAuthService(cfg, userRepo)
	authSvc.SetPhotoRemover(photos.DeleteUserFiles)
	env := &undoEnv{t: t, db: db, txRepo: txRepo, trash: trash, rules: rules, photos: photos, photoDir: cfg.PhotoDir}
	env.router = routes.NewRouter(routes.Dependencies{
		Config: cfg, DB: db, Cache: cache, UserChecker: userRepo,
		AuthCtrl:    controller.NewAuthController(cfg, authSvc, userRepo, refRepo),
		TxCtrl:      controller.NewTransactionController(txSvc),
		TxTrashCtrl: controller.NewTransactionTrashController(trash),
		PhotoCtrl:   controller.NewPhotoController(photos),
		CatCtrl:     controller.NewCategoryController(service.NewCategoryService(refRepo)),
		ExportCtrl:  controller.NewExportController(service.NewExportService(nil, txRepo, userRepo)),
		WebhookCtrl: controller.NewWebhookController(cfg, nil),
		DebtCtrl:    controller.NewDebtController(service.NewDebtService(repository.NewDebtRepository(db), userRepo, refRepo)),
	})

	if env.owner, err = userRepo.CreateOrGetByLineID(ctx, "U_trash_1", "Owner", ""); err != nil {
		t.Fatal(err)
	}
	stranger, err := userRepo.CreateOrGetByLineID(ctx, "U_trash_2", "Stranger", "")
	if err != nil {
		t.Fatal(err)
	}
	env.ownerJWT = mintTestJWT(t, cfg.JWTSecret, env.owner)
	env.strangerJWT = mintTestJWT(t, cfg.JWTSecret, stranger)

	expense := model.TypeExpense
	categories, err := refRepo.ListCategoriesForUser(ctx, env.owner.ID, &expense)
	if err != nil {
		t.Fatal(err)
	}
	for _, cat := range categories {
		switch cat.Name {
		case "food":
			env.food = cat.ID
		case "transport":
			env.travel = cat.ID
		}
	}
	return env
}

func (e *undoEnv) call(method, path, token string, body any, want int, out any) {
	e.t.Helper()
	rec := doJSONRequest(e.t, e.router, method, "/api/v1"+path, token, body)
	if rec.Code != want {
		e.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *undoEnv) add(note string, amount float64, category *uuid.UUID, reviewed bool) uuid.UUID {
	e.t.Helper()
	today := e.owner.Now()
	tx := &model.Transaction{
		UserID: e.owner.ID, LedgerID: e.owner.LedgerID(), Type: model.TypeExpense, CategoryID: category,
		Amount: amount, Date: &today, Note: note, Reviewed: reviewed, Step: model.StepCompleteQuick,
	}
	if err := e.txRepo.Create(context.Background(), tx); err != nil {
		e.t.Fatal(err)
	}
	return tx.ID
}

func (e *undoEnv) listTrash() dto.TransactionTrashResponse {
	e.t.Helper()
	var resp dto.TransactionTrashResponse
	e.call(http.MethodGet, "/transactions/trash", e.ownerJWT, nil, http.StatusOK, &resp)
	return resp
}

// expect checks this month's spending in the list, the totals and the category totals: each comes
// from its own query, and all of them must leave Trash out.
func (e *undoEnv) expect(want float64) {
	e.t.Helper()
	ctx := context.Background()
	var month dto.MonthlyTransactionsResponse
	e.call(http.MethodGet, "/transactions", e.ownerJWT, nil, http.StatusOK, &month)
	if month.Summary.Expense != want {
		e.t.Fatalf("monthly expense = %v, want %v", month.Summary.Expense, want)
	}
	now := e.owner.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	months, err := e.txRepo.GetMonthlyAggregates(ctx, e.owner.ID, e.owner.LedgerID(), start, end)
	if err != nil {
		e.t.Fatal(err)
	}
	categories, err := e.txRepo.GetCategoryExpenseAggregates(ctx, e.owner.ID, e.owner.LedgerID(), start, end)
	if err != nil {
		e.t.Fatal(err)
	}
	var byMonth, byCategory float64
	for _, row := range months {
		byMonth += row.Total
	}
	for _, row := range categories {
		byCategory += row.Total
	}
	if byMonth != want || byCategory != want {
		e.t.Fatalf("totals = %v by month and %v by category, want %v", byMonth, byCategory, want)
	}
	found, err := e.txRepo.SearchCompleted(ctx, e.owner.ID, e.owner.LedgerID(), "", nil, nil, 100)
	if err != nil {
		e.t.Fatal(err)
	}
	var bySearch float64
	for _, tx := range found {
		bySearch += tx.Amount
	}
	if bySearch != want {
		e.t.Fatalf("search total = %v, want %v", bySearch, want)
	}
}

func TestTransactionTrash(t *testing.T) {
	e := newUndoEnv(t)
	ctx := context.Background()
	lunch := e.add("Lunch", 100, &e.food, true)
	taxi := e.add("Taxi", 20, &e.travel, true)
	tea := e.add("Tea", 3, &e.food, true)
	e.expect(123)

	e.call(http.MethodDelete, "/transactions/"+lunch.String(), e.strangerJWT, nil, http.StatusForbidden, nil)
	e.call(http.MethodDelete, "/transactions/"+lunch.String(), e.ownerJWT, nil, http.StatusOK, nil)
	e.expect(23)
	e.call(http.MethodGet, "/transactions/"+lunch.String(), e.ownerJWT, nil, http.StatusNotFound, nil)

	var bulk dto.BulkActionResponse
	e.call(http.MethodPost, "/transactions/bulk-delete", e.ownerJWT, dto.BulkDeleteRequest{IDs: []uuid.UUID{taxi, tea, lunch}}, http.StatusOK, &bulk)
	if bulk.Affected != 2 {
		t.Fatalf("bulk delete moved %d, want 2", bulk.Affected)
	}
	e.expect(0)

	trash := e.listTrash()
	if trash.Total != 3 || len(trash.Items) != 3 || trash.Items[2].ID != lunch || trash.Items[2].CategoryName != "food" {
		t.Fatalf("trash = %+v", trash)
	}
	deleted, err := time.Parse(time.RFC3339, trash.Items[0].DeletedAt)
	if err != nil {
		t.Fatal(err)
	}
	if purge, err := time.Parse(time.RFC3339, trash.Items[0].PurgeAt); err != nil || purge.Sub(deleted) != service.TransactionTrashRetention {
		t.Fatalf("purge_at = %v (%v), want 30 days after %v", purge, err, deleted)
	}

	// Another user sees none of it and can neither restore nor remove it.
	restore := dto.RestoreTransactionsRequest{IDs: []uuid.UUID{lunch, taxi}}
	var foreign dto.TransactionTrashResponse
	e.call(http.MethodGet, "/transactions/trash", e.strangerJWT, nil, http.StatusOK, &foreign)
	if foreign.Total != 0 || len(foreign.Items) != 0 {
		t.Fatalf("stranger sees %+v", foreign)
	}
	e.call(http.MethodPost, "/transactions/trash/restore", e.strangerJWT, restore, http.StatusNotFound, nil)
	e.call(http.MethodDelete, "/transactions/trash/"+lunch.String(), e.strangerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodDelete, "/transactions/trash", e.strangerJWT, nil, http.StatusOK, nil)
	if got := e.listTrash().Total; got != 3 {
		t.Fatalf("trash after stranger = %d, want 3", got)
	}

	e.call(http.MethodPost, "/transactions/trash/restore", e.ownerJWT, restore, http.StatusOK, &bulk)
	if bulk.Affected != 2 {
		t.Fatalf("restored %d, want 2", bulk.Affected)
	}
	e.expect(120)
	// Restoring twice, or removing something that is not in Trash, does nothing.
	e.call(http.MethodPost, "/transactions/trash/restore", e.ownerJWT, restore, http.StatusNotFound, nil)
	e.call(http.MethodDelete, "/transactions/trash/"+lunch.String(), e.ownerJWT, nil, http.StatusNotFound, nil)

	e.call(http.MethodDelete, "/transactions/trash/"+tea.String(), e.ownerJWT, nil, http.StatusNoContent, nil)
	if got := e.listTrash().Total; got != 0 {
		t.Fatalf("trash = %d, want 0", got)
	}

	// The cleanup removes only what has been in Trash for 30 days.
	e.call(http.MethodDelete, "/transactions/"+lunch.String(), e.ownerJWT, nil, http.StatusOK, nil)
	for _, step := range []struct {
		after time.Duration
		want  int64
	}{{service.TransactionTrashRetention - time.Hour, 0}, {service.TransactionTrashRetention + time.Hour, 1}} {
		if n, err := e.trash.PurgeExpired(ctx, time.Now().Add(step.after)); err != nil || n != step.want {
			t.Fatalf("purge after %v = %d, %v; want %d", step.after, n, err, step.want)
		}
	}
	e.expect(20)

	// Emptying removes the rest; an unfinished LINE entry never goes to Trash.
	e.call(http.MethodDelete, "/transactions/"+taxi.String(), e.ownerJWT, nil, http.StatusOK, nil)
	if err := e.txRepo.Create(ctx, &model.Transaction{UserID: e.owner.ID, LedgerID: e.owner.LedgerID(), Type: model.TypeExpense}); err != nil {
		t.Fatal(err)
	}
	if n, err := e.txRepo.DeleteRunning(ctx, e.owner.ID); err != nil || n != 1 {
		t.Fatalf("delete running = %d, %v", n, err)
	}
	e.call(http.MethodDelete, "/transactions/trash", e.ownerJWT, nil, http.StatusOK, &bulk)
	if bulk.Affected != 1 {
		t.Fatalf("emptied %d, want 1", bulk.Affected)
	}
	var rows int64
	if err := e.db.Unscoped().Model(&model.Transaction{}).Where("user_id = ?", e.owner.ID).Count(&rows).Error; err != nil || rows != 0 {
		t.Fatalf("rows left = %d, %v", rows, err)
	}
}

func TestUndoBulkRecategorize(t *testing.T) {
	e := newUndoEnv(t)
	ctx := context.Background()
	const known, fresh = "Known Shop", "Fresh Shop"
	guessed := e.add(known+" - items", 10, nil, false)
	chosen := e.add(fresh+" - items", 20, &e.food, true)
	e.rules.LearnBestEffort(ctx, e.owner.ID, known, e.food)

	learned := func() map[string]uuid.UUID {
		t.Helper()
		rules, err := e.rules.ListLookups(ctx, e.owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]uuid.UUID{}
		for _, rule := range rules {
			out[rule.MerchantKey] = rule.CategoryID
		}
		return out
	}

	var resp dto.BulkRecategorizeResponse
	e.call(http.MethodPost, "/transactions/bulk-recategorize", e.ownerJWT,
		dto.BulkRecategorizeRequest{IDs: []uuid.UUID{guessed, chosen}, CategoryID: e.travel}, http.StatusOK, &resp)
	if resp.Affected != 2 || resp.Undo == nil || len(resp.Undo.Categories) != 2 || len(resp.Undo.Stores) != 2 {
		t.Fatalf("response = %+v", resp)
	}
	if got := learned(); len(got) != 2 || got["known shop"] != e.travel {
		t.Fatalf("learned = %v", got)
	}

	// The undo data of one user changes nothing for another.
	var undone dto.BulkActionResponse
	e.call(http.MethodPost, "/transactions/bulk-recategorize/undo", e.strangerJWT, resp.Undo, http.StatusOK, &undone)
	if undone.Affected != 0 {
		t.Fatalf("stranger changed %d", undone.Affected)
	}

	e.call(http.MethodPost, "/transactions/bulk-recategorize/undo", e.ownerJWT, resp.Undo, http.StatusOK, &undone)
	if undone.Affected != 2 {
		t.Fatalf("undone = %d, want 2", undone.Affected)
	}
	first, err := e.txRepo.FindByID(ctx, guessed)
	if err != nil || first.CategoryID != nil || first.Reviewed {
		t.Fatalf("guessed = %+v, %v", first, err)
	}
	second, err := e.txRepo.FindByID(ctx, chosen)
	if err != nil || second.CategoryID == nil || *second.CategoryID != e.food || !second.Reviewed {
		t.Fatalf("chosen = %+v, %v", second, err)
	}
	if got := learned(); len(got) != 1 || got["known shop"] != e.food {
		t.Fatalf("learned after undo = %v", got)
	}
}

func TestUndoDebtPayment(t *testing.T) {
	e := newUndoEnv(t)
	var debt dto.DebtItem
	e.call(http.MethodPost, "/debts", e.ownerJWT, dto.CreateDebtRequest{Direction: "lent", Counterparty: "Alex", Amount: 1000}, http.StatusCreated, &debt)
	path := "/debts/" + debt.ID.String()
	pay := func(req dto.RecordDebtPaymentRequest) {
		t.Helper()
		e.call(http.MethodPost, path+"/payments", e.ownerJWT, req, http.StatusOK, &debt)
	}
	undo := func() dto.UndoDebtPaymentResponse {
		t.Helper()
		var resp dto.UndoDebtPaymentResponse
		e.call(http.MethodDelete, path+"/payments/"+debt.Payments[0].ID.String(), e.ownerJWT, nil, http.StatusOK, &resp)
		return resp
	}

	pay(dto.RecordDebtPaymentRequest{Amount: 300})
	pay(dto.RecordDebtPaymentRequest{SettleAll: true})
	if debt.Status != model.DebtStatusSettled || len(debt.Payments) != 2 || debt.Payments[0].Amount != 700 {
		t.Fatalf("settled = %+v", debt)
	}

	// Only the owner can undo it, and only with a payment of this IOU.
	e.call(http.MethodDelete, path+"/payments/"+debt.Payments[0].ID.String(), e.strangerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodDelete, path+"/payments/"+uuid.NewString(), e.ownerJWT, nil, http.StatusNotFound, nil)

	// Undoing the last payment keeps the earlier one.
	resp := undo()
	if resp.Debt.Status != model.DebtStatusPartial || resp.Debt.Remaining != 700 || resp.ExpenseTrashed {
		t.Fatalf("after undo = %+v", resp)
	}

	// "Count as expense" also records an expense, which the undo moves to Trash.
	e.call(http.MethodPost, path+"/write-off", e.ownerJWT, nil, http.StatusOK, &debt)
	if debt.Status != model.DebtStatusSettled || !debt.Payments[0].CountedAsExpense || debt.Payments[1].CountedAsExpense {
		t.Fatalf("written off = %+v", debt)
	}
	e.expect(700)
	resp = undo()
	if resp.Debt.Remaining != 700 || !resp.ExpenseTrashed {
		t.Fatalf("after undoing the write-off = %+v", resp)
	}
	e.expect(0)
	if got := e.listTrash().Total; got != 1 {
		t.Fatalf("trash = %d, want the expense", got)
	}

	debt = resp.Debt
	if resp = undo(); resp.Debt.Status != model.DebtStatusOpen || resp.Debt.PaidAmount != 0 {
		t.Fatalf("all undone = %+v", resp)
	}
}
