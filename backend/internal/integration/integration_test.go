//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/bot"
	"gorm.io/gorm"
)

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func setupIntegrationEnv(t *testing.T) (*config.Config, *gorm.DB, *database.Cache) {
	t.Helper()

	cfg := &config.Config{
		AppEnv:             "test",
		StaticDir:          t.TempDir(),
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		JWTSecret:          "integration-test-jwt-secret-key-32-chars",
		JWTTTL:             time.Hour,
		DBHost:             envOrDefault("TEST_DB_HOST", "localhost"),
		DBPort:             envOrDefault("TEST_DB_PORT", "5432"),
		DBUser:             envOrDefault("TEST_DB_USER", "postgres"),
		DBPassword:         envOrDefault("TEST_DB_PASSWORD", "postgres"),
		DBName:             envOrDefault("TEST_DB_NAME", "money_manager"),
		DBSSLMode:          "disable",
		RedisAddr:          envOrDefault("TEST_REDIS_ADDR", "localhost:6379"),
		LineChannelSecret:  "integration-line-secret",
		LineLiffID:         "integration-liff-id",
	}

	db, err := database.NewPostgres(cfg)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}

	cache, err := database.NewRedis(cfg)
	if err != nil {
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
		t.Fatalf("connect redis: %v", err)
	}

	t.Cleanup(func() {
		if cache != nil && cache.Client != nil {
			_ = cache.Client.Close()
		}
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if _, err := database.MigrateUp(ctx, db); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	if err := db.WithContext(ctx).Exec(
		"TRUNCATE TABLE notes, debt_payments, debts, merchant_category_rules, budgets, recurring_transactions, invoice_draws, transactions, ledgers, users, categories, currencies, languages CASCADE",
	).Error; err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	if err := cache.Client.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

	return cfg, db, cache
}

func mintTestJWT(t *testing.T, secret string, user *model.User) string {
	t.Helper()

	now := time.Now()
	claims := middleware.JWTClaims{
		UserID:     user.ID,
		LineUserID: user.LineUserID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signed
}

func doJSONRequest(t *testing.T, router http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var bodyReader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, bodyReader)
	req.RemoteAddr = "127.0.0.1:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMigrationsAndSeeder(t *testing.T) {
	_, db, _ := setupIntegrationEnv(t)
	ctx := context.Background()

	if err := db.WithContext(ctx).Exec(
		"DROP TABLE IF EXISTS schema_migrations, oauth_codes, api_tokens, transaction_photos, notes, debt_payments, debts, merchant_category_rules, budgets, recurring_transactions, invoice_draws, transactions, budgets, ledgers, users, categories, currencies, languages CASCADE",
	).Error; err != nil {
		t.Fatalf("drop tables: %v", err)
	}

	applied, err := database.MigrateUp(ctx, db)
	if err != nil {
		t.Fatalf("first MigrateUp: %v", err)
	}

	expected := []string{
		"001_schema.sql",
		"002_user_email.sql",
		"003_transaction_reviewed.sql",
		"004_debt_split.sql",
		"005_transaction_trash.sql",
		"006_debt_trash.sql",
		"007_transaction_photos.sql",
		"008_api_tokens.sql",
		"009_mcp_oauth.sql",
	}
	if len(applied) != len(expected) {
		t.Fatalf("expected %d migrations applied, got %d (%v)", len(expected), len(applied), applied)
	}
	for i, name := range expected {
		if applied[i] != name {
			t.Fatalf("expected migration[%d] = %q, got %q", i, name, applied[i])
		}
	}

	reapplied, err := database.MigrateUp(ctx, db)
	if err != nil {
		t.Fatalf("second MigrateUp: %v", err)
	}
	if len(reapplied) != 0 {
		t.Fatalf("expected 0 migrations on re-run, got %d (%v)", len(reapplied), reapplied)
	}

	statuses, err := database.MigrateStatus(ctx, db)
	if err != nil {
		t.Fatalf("MigrateStatus: %v", err)
	}
	if len(statuses) != len(expected) {
		t.Fatalf("expected %d migration statuses, got %d", len(expected), len(statuses))
	}
	for _, st := range statuses {
		if !st.Applied || st.AppliedAt == nil {
			t.Fatalf("expected migration %q to be applied, got %+v", st.Version, st)
		}
	}

	if err := seeders.SeedAll(db); err != nil {
		t.Fatalf("SeedAll: %v", err)
	}

	var currencyCount, languageCount, categoryCount int64
	if err := db.Model(&model.Currency{}).Count(&currencyCount).Error; err != nil {
		t.Fatalf("count currencies: %v", err)
	}
	if err := db.Model(&model.Language{}).Count(&languageCount).Error; err != nil {
		t.Fatalf("count languages: %v", err)
	}
	if err := db.Model(&model.Category{}).Where("user_id IS NULL").Count(&categoryCount).Error; err != nil {
		t.Fatalf("count global categories: %v", err)
	}

	if currencyCount != 12 {
		t.Fatalf("expected 12 currencies, got %d", currencyCount)
	}
	if languageCount != 3 {
		t.Fatalf("expected 3 languages, got %d", languageCount)
	}
	if categoryCount != 11 {
		t.Fatalf("expected 11 global categories, got %d", categoryCount)
	}

	// Seeding again (as every server start does) must keep whole-unit currencies at 0
	// decimals; a zero value must not fall back to the column default of 2.
	if err := seeders.SeedAll(db); err != nil {
		t.Fatalf("SeedAll again: %v", err)
	}
	decimals := map[string]int16{}
	var rows []model.Currency
	if err := db.Where("code IN ?", []string{"TWD", "IDR", "JPY", "KRW", "USD"}).Find(&rows).Error; err != nil {
		t.Fatalf("load currencies: %v", err)
	}
	for _, c := range rows {
		decimals[c.Code] = c.Decimals
	}
	for code, want := range map[string]int16{"TWD": 0, "IDR": 0, "JPY": 0, "KRW": 0, "USD": 2} {
		if decimals[code] != want {
			t.Fatalf("%s decimals = %d after seeding, want %d", code, decimals[code], want)
		}
	}
}

func TestUserRepoAndRedisCacheInvalidation(t *testing.T) {
	_, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()

	if _, err := database.MigrateUp(ctx, db); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	if err := seeders.SeedAll(db); err != nil {
		t.Fatalf("SeedAll: %v", err)
	}

	userRepo := repository.NewUserRepository(db, cache)

	u, err := userRepo.CreateOrGetByLineID(ctx, "U_int_1", "Alice", "")
	if err != nil {
		t.Fatalf("CreateOrGetByLineID: %v", err)
	}
	if u.ID == uuid.Nil || u.LineUserID != "U_int_1" {
		t.Fatalf("unexpected created user: %+v", u)
	}

	found, err := userRepo.FindByLineID(ctx, "U_int_1")
	if err != nil {
		t.Fatalf("FindByLineID: %v", err)
	}
	if found.DisplayName != "Alice" {
		t.Fatalf("expected DisplayName Alice, got %q", found.DisplayName)
	}

	const cacheKey = "user:v6:line:U_int_1"
	idCacheKey := fmt.Sprintf("user:v6:id:%s", u.ID)
	exists, err := cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS: %v", err)
	}
	if exists != 1 {
		t.Fatalf("expected redis key %q to exist, got %d", cacheKey, exists)
	}

	if _, err := userRepo.FindByID(ctx, u.ID); err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	idExists, err := cache.Client.Exists(ctx, idCacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS id key: %v", err)
	}
	if idExists != 1 {
		t.Fatalf("expected redis key %q to exist, got %d", idCacheKey, idExists)
	}

	if err := userRepo.UpdateFields(ctx, "U_int_1", map[string]any{"timezone": "Asia/Taipei"}); err != nil {
		t.Fatalf("UpdateFields: %v", err)
	}

	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS after update: %v", err)
	}
	if exists != 0 {
		t.Fatalf("expected redis key %q to be invalidated, got %d", cacheKey, exists)
	}
	idExists, err = cache.Client.Exists(ctx, idCacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS id key after update: %v", err)
	}
	if idExists != 0 {
		t.Fatalf("expected redis key %q to be invalidated, got %d", idCacheKey, idExists)
	}

	updated, err := userRepo.FindByLineID(ctx, "U_int_1")
	if err != nil {
		t.Fatalf("FindByLineID after update: %v", err)
	}
	if updated.Timezone != "Asia/Taipei" {
		t.Fatalf("expected Timezone Asia/Taipei, got %q", updated.Timezone)
	}
	if _, err := userRepo.FindByID(ctx, u.ID); err != nil {
		t.Fatalf("FindByID repopulate: %v", err)
	}

	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS after repopulate: %v", err)
	}
	if exists != 1 {
		t.Fatalf("expected redis key %q to be repopulated, got %d", cacheKey, exists)
	}

	if err := userRepo.DeleteByLineID(ctx, "U_int_1"); err != nil {
		t.Fatalf("DeleteByLineID: %v", err)
	}

	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS after delete: %v", err)
	}
	if exists != 0 {
		t.Fatalf("expected redis key %q to be removed, got %d", cacheKey, exists)
	}
	idExists, err = cache.Client.Exists(ctx, idCacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS id key after delete: %v", err)
	}
	if idExists != 0 {
		t.Fatalf("expected redis key %q to be removed, got %d", idCacheKey, idExists)
	}

	if _, err := userRepo.FindByLineID(ctx, "U_int_1"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected gorm.ErrRecordNotFound after delete, got %v", err)
	}
}

func TestCustomCategoriesAndCacheInvalidation(t *testing.T) {
	_, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()

	if _, err := database.MigrateUp(ctx, db); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	if err := seeders.SeedAll(db); err != nil {
		t.Fatalf("SeedAll: %v", err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	refRepo := repository.NewReferenceRepository(db, cache)

	u, err := userRepo.CreateOrGetByLineID(ctx, "U_cat_1", "Bob", "")
	if err != nil {
		t.Fatalf("CreateOrGetByLineID: %v", err)
	}

	cats, err := refRepo.ListCategoriesForUser(ctx, u.ID, nil)
	if err != nil {
		t.Fatalf("ListCategoriesForUser: %v", err)
	}
	if len(cats) != 11 {
		t.Fatalf("expected 11 global categories, got %d", len(cats))
	}

	cacheKey := fmt.Sprintf("ref:categories:u:%s:type:all", u.ID)
	exists, err := cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS: %v", err)
	}
	if exists != 1 {
		t.Fatalf("expected redis key %q to exist, got %d", cacheKey, exists)
	}

	boba, err := refRepo.CreateUserCategory(ctx, u.ID, model.TypeExpense, "boba", []string{"milk tea", "bubble tea"})
	if err != nil {
		t.Fatalf("CreateUserCategory: %v", err)
	}

	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS after create: %v", err)
	}
	if exists != 0 {
		t.Fatalf("expected redis key %q to be invalidated after create, got %d", cacheKey, exists)
	}

	matched, err := refRepo.FindNearestCategoryForUser(ctx, u.ID, "milk tea")
	if err != nil {
		t.Fatalf("FindNearestCategoryForUser: %v", err)
	}
	if matched.Name != "boba" {
		t.Fatalf("expected matched category 'boba', got %q", matched.Name)
	}

	var globalCat *model.Category
	for i := range cats {
		if cats[i].UserID == nil {
			globalCat = &cats[i]
			break
		}
	}
	if globalCat == nil {
		t.Fatal("expected at least one global category")
	}

	rows, err := refRepo.DeleteUserCategory(ctx, u.ID, globalCat.ID)
	if err != nil {
		t.Fatalf("DeleteUserCategory global: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected 0 rows deleted for global category, got %d", rows)
	}

	// Repopulate user category cache so we verify DeleteUserCategory invalidates it.
	if _, err := refRepo.ListCategoriesForUser(ctx, u.ID, nil); err != nil {
		t.Fatalf("ListCategoriesForUser repopulate: %v", err)
	}
	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil || exists != 1 {
		t.Fatalf("expected cache key %q repopulated, exists=%d err=%v", cacheKey, exists, err)
	}

	rows, err = refRepo.DeleteUserCategory(ctx, u.ID, boba.ID)
	if err != nil {
		t.Fatalf("DeleteUserCategory boba: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 row deleted for user category, got %d", rows)
	}

	exists, err = cache.Client.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("redis EXISTS after delete: %v", err)
	}
	if exists != 0 {
		t.Fatalf("expected redis key %q to be invalidated after delete, got %d", cacheKey, exists)
	}
}

func TestHTTPHandlersEndToEnd(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()

	if _, err := database.MigrateUp(ctx, db); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	if err := seeders.SeedAll(db); err != nil {
		t.Fatalf("SeedAll: %v", err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	budgetRepo := repository.NewBudgetRepository(db)
	recurringRepo := repository.NewRecurringRepository(db)
	invoiceDrawRepo := repository.NewInvoiceDrawRepository(db)
	merchantRuleRepo := repository.NewMerchantRuleRepository(db)
	debtRepo := repository.NewDebtRepository(db)
	ledgerRepo := repository.NewLedgerRepository(db)

	authSvc := service.NewAuthService(cfg, userRepo)
	txSvc := service.NewTransactionService(txRepo, userRepo)
	txSvc.SetLedgerFinder(ledgerRepo)
	txSvc.SetCategoryFinder(refRepo)
	merchantRuleSvc := service.NewMerchantRuleService(merchantRuleRepo, refRepo)
	txSvc.SetMerchantRuleService(merchantRuleSvc)
	catSvc := service.NewCategoryService(refRepo)
	sender := &recordingSender{}
	exportSvc := service.NewExportService(sender, txRepo, userRepo)
	emailSvc := service.NewEmailService(userRepo, repository.NewEmailCodeRepository(cache), sender, cfg.JWTSecret, "https://money.example.com")
	budgetSvc := service.NewBudgetService(budgetRepo, txRepo, userRepo, refRepo)
	recurringSvc := service.NewRecurringService(recurringRepo, txRepo, userRepo, refRepo)
	debtSvc := service.NewDebtService(debtRepo, userRepo, refRepo)
	invoiceSvc := service.NewInvoiceService(txRepo, userRepo)
	invoiceSvc.SetDrawFinder(invoiceDrawRepo)
	invoiceSvc.SetCategoryLister(refRepo)
	invoiceSvc.SetMerchantRuleService(merchantRuleSvc)
	invoiceSvc.SetLedgerFinder(ledgerRepo)
	ledgerSvc := service.NewLedgerService(ledgerRepo, userRepo, refRepo)
	botSvc := bot.NewService(cfg, nil, userRepo, txRepo, refRepo, nil)
	botSvc.SetMerchantRuleService(merchantRuleSvc)
	botSvc.SetDebtService(debtSvc)

	authCtrl := controller.NewAuthController(cfg, authSvc, userRepo, refRepo)
	txCtrl := controller.NewTransactionController(txSvc)
	catCtrl := controller.NewCategoryController(catSvc)
	exportCtrl := controller.NewExportController(exportSvc)
	emailCtrl := controller.NewEmailController(cfg, emailSvc)
	webhookCtrl := controller.NewWebhookController(cfg, botSvc)
	budgetCtrl := controller.NewBudgetController(budgetSvc)
	recurringCtrl := controller.NewRecurringController(recurringSvc)
	invoiceCtrl := controller.NewInvoiceController(invoiceSvc)
	merchantRuleCtrl := controller.NewMerchantRuleController(merchantRuleSvc)
	debtCtrl := controller.NewDebtController(debtSvc)
	ledgerCtrl := controller.NewLedgerController(ledgerSvc)

	router := routes.NewRouter(routes.Dependencies{
		Config:           cfg,
		DB:               db,
		Cache:            cache,
		UserChecker:      userRepo,
		AuthCtrl:         authCtrl,
		TxCtrl:           txCtrl,
		CatCtrl:          catCtrl,
		ExportCtrl:       exportCtrl,
		EmailCtrl:        emailCtrl,
		WebhookCtrl:      webhookCtrl,
		BudgetCtrl:       budgetCtrl,
		RecurringCtrl:    recurringCtrl,
		InvoiceCtrl:      invoiceCtrl,
		MerchantRuleCtrl: merchantRuleCtrl,
		DebtCtrl:         debtCtrl,
		LedgerCtrl:       ledgerCtrl,
	})

	u1, err := userRepo.CreateOrGetByLineID(ctx, "U_http_1", "User One", "")
	if err != nil {
		t.Fatalf("create u1: %v", err)
	}
	u2, err := userRepo.CreateOrGetByLineID(ctx, "U_http_2", "User Two", "")
	if err != nil {
		t.Fatalf("create u2: %v", err)
	}

	jwt1 := mintTestJWT(t, cfg.JWTSecret, u1)
	jwt2 := mintTestJWT(t, cfg.JWTSecret, u2)

	// 1. GET /health
	rec := doJSONRequest(t, router, http.MethodGet, "/health", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var healthResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &healthResp); err != nil {
		t.Fatalf("unmarshal /health: %v", err)
	}
	if healthResp["postgres"] != "up" || healthResp["redis"] != "up" {
		t.Fatalf("unexpected /health payload: %+v", healthResp)
	}

	// 2. GET /api/v1/settings/options
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/settings/options", jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/settings/options status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var opts dto.SettingsOptionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &opts); err != nil {
		t.Fatalf("unmarshal settings options: %v", err)
	}
	if len(opts.Currencies) != 12 || len(opts.Languages) != 3 {
		t.Fatalf("expected 12 currencies & 3 languages, got %d & %d", len(opts.Currencies), len(opts.Languages))
	}

	var usdID, zhTWID uuid.UUID
	for _, cur := range opts.Currencies {
		if cur.Code == "USD" {
			usdID = cur.ID
			break
		}
	}
	for _, lang := range opts.Languages {
		if lang.Code == "zh-TW" {
			zhTWID = lang.ID
			break
		}
	}
	if usdID == uuid.Nil || zhTWID == uuid.Nil {
		t.Fatalf("missing USD (%d) or zh-TW (%d) in settings options", usdID, zhTWID)
	}

	// 3. PUT /api/v1/auth/me
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me", jwt1, dto.UpdatePreferencesRequest{
		LanguageID: zhTWID,
		CurrencyID: usdID,
		Timezone:   "Asia/Taipei",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/auth/me status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var meResp dto.AuthUserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &meResp); err != nil {
		t.Fatalf("unmarshal /auth/me: %v", err)
	}
	if meResp.CurrencyDecimals != 2 || meResp.LanguageCode != "zh-TW" || meResp.Timezone != "Asia/Taipei" {
		t.Fatalf("unexpected /auth/me response: %+v", meResp)
	}

	// Resolve an expense category ID for transaction creation.
	expenseType := model.TypeExpense
	expCats, err := refRepo.ListCategoriesForUser(ctx, u1.ID, &expenseType)
	if err != nil || len(expCats) == 0 {
		t.Fatalf("ListCategoriesForUser: err=%v len=%d", err, len(expCats))
	}
	catID := expCats[0].ID

	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatalf("load Asia/Taipei: %v", err)
	}
	today := time.Now().In(loc).Format("2006-01-02")

	// 4. POST /api/v1/transactions (12.50 and 45.75) -> GET /api/v1/transactions
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     12.50,
		Note:       "coffee",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tx1 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tx1 model.Transaction
	if err := json.Unmarshal(rec.Body.Bytes(), &tx1); err != nil {
		t.Fatalf("unmarshal tx1: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     45.75,
		Note:       "dinner",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tx2 status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/transactions", jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/transactions status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var monthly dto.MonthlyTransactionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &monthly); err != nil {
		t.Fatalf("unmarshal monthly transactions: %v", err)
	}
	if monthly.Summary.Expense != 58.25 || monthly.Summary.CurrencyDecimals != 2 {
		t.Fatalf("expected expense=58.25 and currency_decimals=2, got %+v", monthly.Summary)
	}

	// 5. PUT /api/v1/transactions/:id -> verify updated amount
	tx1Path := fmt.Sprintf("/api/v1/transactions/%s", tx1.ID)
	rec = doJSONRequest(t, router, http.MethodPut, tx1Path, jwt1, dto.UpdateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     20.25,
		Note:       "updated coffee",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT %s status = %d, body = %s", tx1Path, rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, tx1Path, jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, body = %s", tx1Path, rec.Code, rec.Body.String())
	}
	var updatedTx dto.TransactionItem
	if err := json.Unmarshal(rec.Body.Bytes(), &updatedTx); err != nil {
		t.Fatalf("unmarshal updated tx: %v", err)
	}
	if updatedTx.Amount != 20.25 {
		t.Fatalf("expected updated amount 20.25, got %v", updatedTx.Amount)
	}

	// 6. Ownership check with u2 JWT
	rec = doJSONRequest(t, router, http.MethodGet, tx1Path, jwt2, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("u2 GET %s expected 403, got %d (%s)", tx1Path, rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodDelete, tx1Path, jwt2, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("u2 DELETE %s expected 403, got %d (%s)", tx1Path, rec.Code, rec.Body.String())
	}

	// 7. DELETE /api/v1/transactions/:id with u1 JWT
	rec = doJSONRequest(t, router, http.MethodDelete, tx1Path, jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("u1 DELETE %s expected 200, got %d (%s)", tx1Path, rec.Code, rec.Body.String())
	}

	// 8. GET /api/v1/export/download with u1 JWT
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/export/download", jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/export/download status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("expected spreadsheetml.sheet Content-Type, got %q", ct)
	}
	bodyBytes := rec.Body.Bytes()
	if len(bodyBytes) < 2 || bodyBytes[0] != 0x50 || bodyBytes[1] != 0x4b {
		t.Fatalf("expected xlsx body starting with PK (0x50, 0x4b), got len=%d prefix=%v", len(bodyBytes), bodyBytes[:min(4, len(bodyBytes))])
	}

	// 8b. Exports by email only go to the user's own verified address
	assertVerifiedEmailExport(t, router, exportSvc, sender, jwt1, jwt2)

	// 9. Rate limiting on POST /api/v1/auth/liff (limit 20/min)
	for i := 1; i <= 20; i++ {
		rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/liff", "", dto.LiffAuthRequest{
			IDToken: "dummy",
		})
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d unexpectedly rate-limited with 429", i)
		}
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/liff", "", dto.LiffAuthRequest{
		IDToken: "dummy",
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("21st request expected 429 Too Many Requests, got %d (%s)", rec.Code, rec.Body.String())
	}
	if retryAfter := rec.Header().Get("Retry-After"); retryAfter == "" {
		t.Fatal("expected non-empty Retry-After header on 429 response")
	}

	// 10. Cross-tenant custom category IDOR (403) and wrong category type (400)
	u1CustomCat, err := refRepo.CreateUserCategory(ctx, u1.ID, model.TypeExpense, "u1-secret-cat", nil)
	if err != nil {
		t.Fatalf("CreateUserCategory: %v", err)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt2, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: u1CustomCat.ID,
		Amount:     10,
		Note:       "idor attempt",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant category expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type:       model.TypeIncome,
		Date:       today,
		CategoryID: u1CustomCat.ID,
		Amount:     10,
		Note:       "wrong type",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong category type expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 11. Concurrent PUT /api/v1/budgets (8 goroutines upserting overall budget simultaneously)
	var budgetWG sync.WaitGroup
	budgetCodes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		budgetWG.Add(1)
		go func(idx int) {
			defer budgetWG.Done()
			r := doJSONRequest(t, router, http.MethodPut, "/api/v1/budgets", jwt1, dto.UpsertBudgetRequest{
				Amount: 1000 + float64(idx),
			})
			budgetCodes <- r.Code
		}(i)
	}
	budgetWG.Wait()
	close(budgetCodes)
	for code := range budgetCodes {
		if code != http.StatusOK {
			t.Fatalf("concurrent PUT /api/v1/budgets expected 200, got %d", code)
		}
	}

	// 12. RecurringService.ProcessDue atomic execution in Asia/Taipei timezone
	nowTaipei := time.Now().In(loc)
	if _, err := recurringSvc.Create(ctx, u1.ID, dto.CreateRecurringRequest{
		Type:       model.TypeExpense,
		CategoryID: catID,
		Amount:     99.5,
		Note:       "taipei-recurring",
		Frequency:  "monthly",
		DayOfMonth: nowTaipei.Day(),
	}); err != nil {
		t.Fatalf("Create recurring: %v", err)
	}
	processed, err := recurringSvc.ProcessDue(ctx, nowTaipei)
	if err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if processed != 1 {
		t.Fatalf("expected 1 recurring processed, got %d", processed)
	}
	processedAgain, err := recurringSvc.ProcessDue(ctx, nowTaipei)
	if err != nil {
		t.Fatalf("ProcessDue second run: %v", err)
	}
	if processedAgain != 0 {
		t.Fatalf("expected 0 recurring processed on second run same day, got %d", processedAgain)
	}

	// 13. GET /api/v1/export/download?format=pdf with Traditional Chinese note ("牛肉麵")
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     150,
		Note:       "牛肉麵",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST chinese note tx status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/export/download?format=pdf", jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/export/download?format=pdf status = %d, body = %s", rec.Code, rec.Body.String())
	}
	pdfBody := rec.Body.String()
	for _, token := range []string{"%PDF-1.", "/Subtype /Type0", "/Subtype /CIDFontType2", "/Subtype /Image", "%%EOF"} {
		if !strings.Contains(pdfBody, token) {
			t.Fatalf("expected CJK PDF to contain %q", token)
		}
	}

	// 13b. Tags on create/export + bulk recategorize & bulk delete
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     220,
		Note:       "Ramen #tokyo-trip",
		Tags:       []string{"Reimbursable"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tagged tx status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var taggedTx struct {
		ID   uuid.UUID `json:"id"`
		Tags []string  `json:"tags"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &taggedTx); err != nil {
		t.Fatalf("unmarshal tagged tx: %v", err)
	}
	if len(taggedTx.Tags) != 2 {
		t.Fatalf("expected 2 merged tags, got %v", taggedTx.Tags)
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/export/download?format=csv&tag=tokyo-trip", jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "#tokyo-trip") {
		t.Fatalf("tag-filtered CSV export failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions/bulk-recategorize", jwt1, dto.BulkRecategorizeRequest{
		IDs:        []uuid.UUID{taggedTx.ID},
		CategoryID: catID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk-recategorize status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// User 2 owns a transaction that user 1 tries to bulk-delete alongside their own.
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt2, dto.CreateTransactionRequest{
		Type:       model.TypeExpense,
		Date:       today,
		CategoryID: catID,
		Amount:     33,
		Note:       "user2 bulk delete target",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST u2 tx status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var u2Tx struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &u2Tx); err != nil {
		t.Fatalf("unmarshal u2 tx: %v", err)
	}
	u2TxPath := fmt.Sprintf("/api/v1/transactions/%s", u2Tx.ID)

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions/bulk-delete", jwt1, dto.BulkDeleteRequest{
		IDs: []uuid.UUID{taggedTx.ID, u2Tx.ID},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":1`) {
		t.Fatalf("bulk-delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodGet, u2TxPath, jwt2, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("u2 tx should survive user 1 bulk-delete, GET %s = %d (%s)", u2TxPath, rec.Code, rec.Body.String())
	}

	// 13c. Taiwan carrier barcode update, validation, and clear
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/carrier-code", jwt1, dto.UpdateCarrierCodeRequest{
		CarrierCode: " /ab12+-. ",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"carrier_code":"/AB12+-."`) {
		t.Fatalf("PUT carrier-code valid status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"carrier_code":"/AB12+-."`) {
		t.Fatalf("GET /auth/me after carrier-code update = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/carrier-code", jwt1, dto.UpdateCarrierCodeRequest{
		CarrierCode: "INVALID",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT carrier-code invalid expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/carrier-code", jwt1, dto.UpdateCarrierCodeRequest{
		CarrierCode: "",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"carrier_code":""`) {
		t.Fatalf("PUT carrier-code clear status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 13c-2. LINE chat menu choice: empty update rejected, preference and app theme saved
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/chat-menu", jwt1, dto.UpdateChatMenuRequest{})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to update") {
		t.Fatalf("PUT chat-menu empty expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/chat-menu", jwt1, dto.UpdateChatMenuRequest{
		Preference: "dark",
		AppTheme:   "light",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"chat_menu_theme":"dark"`) {
		t.Fatalf("PUT chat-menu dark status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/chat-menu", jwt1, dto.UpdateChatMenuRequest{
		Preference: "sepia",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT chat-menu invalid expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/auth/me/chat-menu", jwt1, dto.UpdateChatMenuRequest{
		Preference: "auto",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"chat_menu_theme":"auto"`) {
		t.Fatalf("PUT chat-menu auto status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 13d. Smart Merchant-to-Category rules CRUD, IDOR isolation, and auto-learn on recategorize
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/merchant-rules", jwt1, dto.UpsertMerchantRuleRequest{
		Pattern:    "統一超商",
		CategoryID: catID,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"merchant_key":"統一超商"`) {
		t.Fatalf("PUT /api/v1/merchant-rules store status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var createdRule dto.MerchantRuleItem
	if err := json.Unmarshal(rec.Body.Bytes(), &createdRule); err != nil {
		t.Fatalf("unmarshal createdRule: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/merchant-rules", jwt1, dto.UpsertMerchantRuleRequest{
		Pattern:    "tax:22555003",
		CategoryID: catID,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"merchant_key":"tax:22555003"`) {
		t.Fatalf("PUT /api/v1/merchant-rules tax status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/merchant-rules", jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tax:22555003") {
		t.Fatalf("GET /api/v1/merchant-rules status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// IDOR check: user 2 cannot delete user 1's rule
	rec = doJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/merchant-rules/%s", createdRule.ID), jwt2, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR DELETE merchant rule expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Delete own rule
	rec = doJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/merchant-rules/%s", createdRule.ID), jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE merchant rule status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 13e. Lending & Borrowing (IOU) CRUD, partial payment, write-off, and IDOR isolation
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/debts", jwt1, dto.CreateDebtRequest{
		Direction:    model.DebtDirectionLent,
		Counterparty: "Alex",
		Amount:       1000,
		Note:         "Dinner",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/debts status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var createdDebt dto.DebtItem
	if err := json.Unmarshal(rec.Body.Bytes(), &createdDebt); err != nil {
		t.Fatalf("unmarshal createdDebt: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/debts/%s/payments", createdDebt.ID), jwt1, dto.RecordDebtPaymentRequest{
		Amount: 400,
		Note:   "Partial",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"partial"`) {
		t.Fatalf("POST debt payment status = %d, body = %s", rec.Code, rec.Body.String())
	}

	debtURL := fmt.Sprintf("/api/v1/debts/%s", createdDebt.ID)
	rec = doJSONRequest(t, router, http.MethodGet, debtURL, jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"remaining":600`) {
		t.Fatalf("GET debt status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPut, debtURL, jwt1, dto.UpdateDebtRequest{
		Direction: model.DebtDirectionLent, Counterparty: "Alex", Amount: 300, Note: "Dinner",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT debt below paid expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPut, debtURL, jwt1, dto.UpdateDebtRequest{
		Direction: model.DebtDirectionLent, Counterparty: "Alex", Amount: 1200, DueDate: "2026-12-31", Note: "Dinner + drinks",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"remaining":800`) ||
		!strings.Contains(rec.Body.String(), `"due_date":"2026-12-31"`) {
		t.Fatalf("PUT debt status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// IDOR check: user 2 cannot read, edit, pay or delete user 1's debt
	rec = doJSONRequest(t, router, http.MethodGet, debtURL, jwt2, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR GET debt expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPut, debtURL, jwt2, dto.UpdateDebtRequest{
		Direction: model.DebtDirectionLent, Counterparty: "Mallory", Amount: 1,
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR PUT debt expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/debts/%s/payments", createdDebt.ID), jwt2, dto.RecordDebtPaymentRequest{
		SettleAll: true,
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR POST debt payment expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/debts/%s/write-off", createdDebt.ID), jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"settled"`) {
		t.Fatalf("POST write-off status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/debts", jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total_owed_to_you":0`) {
		t.Fatalf("GET /api/v1/debts status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/debts/%s", createdDebt.ID), jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/debts status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Counting a borrowed IOU as an expense: both are saved together, or neither is
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/debts", jwt1, dto.CreateDebtRequest{
		Direction: model.DebtDirectionBorrowed, Counterparty: "Budi", Amount: 300, Note: "Taxi",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST borrowed debt status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var borrowed dto.DebtItem
	if err := json.Unmarshal(rec.Body.Bytes(), &borrowed); err != nil {
		t.Fatalf("unmarshal borrowed debt: %v", err)
	}
	repaidExpenses := func() int64 {
		t.Helper()
		var count int64
		if err := db.Model(&model.Transaction{}).
			Where("note = ? AND amount = ? AND type = ? AND category_id IS NOT NULL", "Repaid: Budi - Taxi", 300, model.TypeExpense).
			Count(&count).Error; err != nil {
			t.Fatalf("count repaid expenses: %v", err)
		}
		return count
	}

	_, _, err = debtRepo.SettleAsExpense(context.Background(), u1.ID, borrowed.ID, time.Now(), "fails",
		func(debt *model.Debt, settled float64) *model.Transaction {
			// No such ledger, so the database refuses the expense.
			return &model.Transaction{UserID: debt.UserID, LedgerID: uuid.New(), Type: model.TypeExpense, Amount: settled}
		})
	if err == nil {
		t.Fatal("SettleAsExpense with an invalid expense expected an error")
	}
	borrowedURL := fmt.Sprintf("/api/v1/debts/%s", borrowed.ID)
	rec = doJSONRequest(t, router, http.MethodGet, borrowedURL, jwt1, nil)
	if !strings.Contains(rec.Body.String(), `"remaining":300`) || !strings.Contains(rec.Body.String(), `"payments":[]`) {
		t.Fatalf("a failed expense must leave the IOU open, got %s", rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, borrowedURL+"/write-off", jwt2, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR write-off expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPost, borrowedURL+"/write-off", jwt1, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"settled"`) {
		t.Fatalf("POST borrowed write-off status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPost, borrowedURL+"/write-off", jwt1, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("second write-off expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := repaidExpenses(); got != 1 {
		t.Fatalf("repaid expenses = %d, want 1", got)
	}

	// 13f. Ledgers: separate books per currency, data scoping, budgets per ledger, and IDOR isolation
	listLedgers := func(token string) dto.LedgerListResponse {
		t.Helper()
		r := doJSONRequest(t, router, http.MethodGet, "/api/v1/ledgers", token, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/ledgers status = %d, body = %s", r.Code, r.Body.String())
		}
		var out dto.LedgerListResponse
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal ledgers: %v", err)
		}
		return out
	}
	monthExpense := func() float64 {
		t.Helper()
		r := doJSONRequest(t, router, http.MethodGet, "/api/v1/transactions", jwt1, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/transactions status = %d, body = %s", r.Code, r.Body.String())
		}
		var out dto.MonthlyTransactionsResponse
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal monthly: %v", err)
		}
		return out.Summary.Expense
	}

	var mainLedgerID uuid.UUID
	for _, l := range listLedgers(jwt1).Ledgers {
		if l.Active && l.CurrencyCode == "USD" {
			mainLedgerID = l.ID
		}
	}
	if mainLedgerID == uuid.Nil {
		t.Fatal("u1's active ledger should be in USD (currency set in step 3)")
	}
	mainExpense := monthExpense()

	var idrID uuid.UUID
	if err := db.Raw("SELECT id FROM currencies WHERE code = 'IDR'").Row().Scan(&idrID); err != nil || idrID == uuid.Nil {
		t.Fatalf("find IDR currency: id=%s err=%v", idrID, err)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/ledgers", jwt1, dto.CreateLedgerRequest{Name: "Bali", CurrencyID: idrID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/ledgers status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var bali dto.LedgerItem
	if err := json.Unmarshal(rec.Body.Bytes(), &bali); err != nil || bali.Active {
		t.Fatalf("created ledger = %+v (err %v), want inactive", bali, err)
	}

	// Another user can neither switch to nor edit u1's ledger.
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/ledgers/%s/activate", bali.ID), jwt2, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("u2 activating u1's ledger: status = %d, want 404", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPut, fmt.Sprintf("/api/v1/ledgers/%s", bali.ID), jwt2, dto.UpdateLedgerRequest{Name: "x", CurrencyID: idrID})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("u2 editing u1's ledger: status = %d, want 404", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/ledgers/%s/activate", bali.ID), jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("activate Bali status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", jwt1, nil)
	var meBali dto.AuthUserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &meBali); err != nil {
		t.Fatalf("unmarshal /auth/me: %v", err)
	}
	if meBali.CurrencyCode != "IDR" || meBali.ActiveLedgerID != bali.ID || meBali.ActiveLedgerName != "Bali" {
		t.Fatalf("after switching, /auth/me = %+v, want the Bali IDR ledger", meBali)
	}

	// The new ledger starts empty; its entries and budgets never mix with the main ledger's.
	if got := monthExpense(); got != 0 {
		t.Fatalf("Bali ledger expense = %v, want 0", got)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type: model.TypeExpense, Date: today, CategoryID: catID, Amount: 50000, Note: "nasi goreng",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tx in Bali status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := monthExpense(); got != 50000 {
		t.Fatalf("Bali ledger expense = %v, want 50000", got)
	}
	rec = doJSONRequest(t, router, http.MethodPut, "/api/v1/budgets", jwt1, dto.UpsertBudgetRequest{Amount: 2000000})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT Bali overall budget status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Archiving the active ledger is refused.
	rec = doJSONRequest(t, router, http.MethodPut, fmt.Sprintf("/api/v1/ledgers/%s", bali.ID), jwt1, dto.UpdateLedgerRequest{Name: "Bali", CurrencyID: idrID, Archived: true})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("archive active ledger status = %d, want 400", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/ledgers/%s/activate", mainLedgerID), jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch back status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := monthExpense(); got != mainExpense {
		t.Fatalf("main ledger expense = %v, want unchanged %v", got, mainExpense)
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/budgets", jwt1, nil)
	var mainBudget dto.BudgetStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &mainBudget); err != nil {
		t.Fatalf("unmarshal budgets: %v", err)
	}
	if mainBudget.Overall == nil || mainBudget.Overall.Limit >= 2000000 {
		t.Fatalf("main ledger budget = %+v, want the step 11 budget, not Bali's", mainBudget.Overall)
	}

	// 13f2. Hiding cents on the active ledger shows its amounts in whole units.
	meDecimals := func() int {
		t.Helper()
		r := doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", jwt1, nil)
		var me dto.AuthUserResponse
		if err := json.Unmarshal(r.Body.Bytes(), &me); err != nil {
			t.Fatalf("unmarshal /auth/me: %v", err)
		}
		return me.CurrencyDecimals
	}
	for _, hide := range []bool{true, false} {
		rec = doJSONRequest(t, router, http.MethodPut, fmt.Sprintf("/api/v1/ledgers/%s", mainLedgerID), jwt1, dto.UpdateLedgerRequest{CurrencyID: usdID, HideCents: hide})
		if rec.Code != http.StatusOK {
			t.Fatalf("set hide_cents=%v status = %d, body = %s", hide, rec.Code, rec.Body.String())
		}
		want := 2
		if hide {
			want = 0
		}
		if got := meDecimals(); got != want {
			t.Fatalf("hide_cents=%v: /auth/me currency_decimals = %d, want %d", hide, got, want)
		}
	}

	// 13g. LINE chat has its own ledger: setting it leaves the app's ledger alone, it cannot
	// be archived, and only the owner can set it.
	lineDefaultPath := fmt.Sprintf("/api/v1/ledgers/%s/line-default", bali.ID)
	rec = doJSONRequest(t, router, http.MethodPost, lineDefaultPath, jwt2, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("u2 setting u1's LINE ledger: status = %d, want 404", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, lineDefaultPath, jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("set LINE ledger status = %d, body = %s", rec.Code, rec.Body.String())
	}
	for _, l := range listLedgers(jwt1).Ledgers {
		if (l.ID == mainLedgerID) != l.Active || (l.ID == bali.ID) != l.LineDefault {
			t.Fatalf("ledger %+v: want the app on the main ledger and LINE on Bali", l)
		}
	}
	if got := monthExpense(); got != mainExpense {
		t.Fatalf("app ledger expense = %v after setting LINE ledger, want unchanged %v", got, mainExpense)
	}
	rec = doJSONRequest(t, router, http.MethodPut, fmt.Sprintf("/api/v1/ledgers/%s", bali.ID), jwt1, dto.UpdateLedgerRequest{Name: "Bali", CurrencyID: idrID, Archived: true})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("archive LINE ledger status = %d, want 400", rec.Code)
	}

	// 13h. Moving a transaction to another ledger, only to the user's own open ledgers.
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", jwt1, dto.CreateTransactionRequest{
		Type: model.TypeExpense, Date: today, CategoryID: catID, Amount: 30, Note: "logged in the wrong ledger",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tx to move status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var toMove model.Transaction
	if err := json.Unmarshal(rec.Body.Bytes(), &toMove); err != nil {
		t.Fatalf("unmarshal tx to move: %v", err)
	}
	movePath := fmt.Sprintf("/api/v1/transactions/%s", toMove.ID)
	moveTo := func(ledgerID uuid.UUID) *httptest.ResponseRecorder {
		return doJSONRequest(t, router, http.MethodPut, movePath, jwt1, dto.UpdateTransactionRequest{
			Type: model.TypeExpense, Date: today, CategoryID: catID, Amount: 30, Note: "logged in the wrong ledger", LedgerID: &ledgerID,
		})
	}
	var u2LedgerID uuid.UUID
	if err := db.Raw("SELECT active_ledger_id FROM users WHERE id = ?", u2.ID).Row().Scan(&u2LedgerID); err != nil || u2LedgerID == uuid.Nil {
		t.Fatalf("find u2 ledger: id=%d err=%v", u2LedgerID, err)
	}
	if rec = moveTo(u2LedgerID); rec.Code != http.StatusBadRequest {
		t.Fatalf("move into u2's ledger: status = %d, want 400", rec.Code)
	}
	if rec = moveTo(bali.ID); rec.Code != http.StatusOK {
		t.Fatalf("move to Bali status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := monthExpense(); got != mainExpense {
		t.Fatalf("main ledger expense after the move = %v, want %v", got, mainExpense)
	}
	rec = doJSONRequest(t, router, http.MethodGet, movePath, jwt1, nil)
	var moved dto.TransactionItem
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil || moved.LedgerID != bali.ID {
		t.Fatalf("moved tx = %+v (err %v), want ledger %d", moved, err, bali.ID)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/ledgers/%s/line-default", mainLedgerID), jwt1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("LINE back to main status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPut, fmt.Sprintf("/api/v1/ledgers/%s", bali.ID), jwt1, dto.UpdateLedgerRequest{Name: "Bali", CurrencyID: idrID, Archived: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("archive inactive ledger status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/ledgers/%s/activate", bali.ID), jwt1, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("activate archived ledger status = %d, want 400", rec.Code)
	}

	// 14. DELETE /api/v1/auth/me deletes user data and immediately revokes JWT (401)
	rec = doJSONRequest(t, router, http.MethodDelete, "/api/v1/auth/me", jwt2, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/auth/me status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", jwt2, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deleted user JWT expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
}
