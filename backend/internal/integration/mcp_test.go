//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/mcpserver"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

func newAssistantRouter(cfg *config.Config, db *gorm.DB, cache *database.Cache, enabled bool) *gin.Engine {
	cfg.MCPEnabled = enabled
	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	recurringRepo := repository.NewRecurringRepository(db)
	txSvc := service.NewTransactionService(txRepo, userRepo)
	txSvc.SetCategoryFinder(refRepo)
	catSvc := service.NewCategoryService(refRepo)
	deps := routes.Dependencies{
		Config: cfg, DB: db, Cache: cache, UserChecker: userRepo,
		AuthCtrl:    controller.NewAuthController(cfg, service.NewAuthService(cfg, userRepo), userRepo, refRepo),
		TxCtrl:      controller.NewTransactionController(txSvc),
		CatCtrl:     controller.NewCategoryController(catSvc),
		ExportCtrl:  controller.NewExportController(service.NewExportService(nil, txRepo, userRepo)),
		WebhookCtrl: controller.NewWebhookController(cfg, nil),
	}
	if enabled {
		tokenRepo := repository.NewAPITokenRepository(db)
		tokens := service.NewAPITokenService(tokenRepo)
		oauth := service.NewOAuthService(repository.NewOAuthRepository(db), tokenRepo,
			cfg.JWTSecret, testIssuer, testIssuer+routes.MCPPath, nil)
		deps.OAuthCtrl = controller.NewOAuthController(oauth)
		deps.APITokenCtrl = controller.NewAPITokenController(tokens)
		deps.MCPCtrl = controller.NewMCPController(tokens, oauth, mcpserver.New(mcpserver.Services{
			Transactions: txSvc,
			Budgets:      service.NewBudgetService(repository.NewBudgetRepository(db), txRepo, userRepo, refRepo),
			Recurring:    service.NewRecurringService(recurringRepo, txRepo, userRepo, refRepo),
			Categories:   catSvc,
			Ledgers:      service.NewLedgerService(repository.NewLedgerRepository(db), userRepo, refRepo),
		}), cfg.CORSAllowedOrigins)
	}
	return routes.NewRouter(deps)
}

func callAssistant(router http.Handler, token, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func toolCall(name, args string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)
}

func TestAssistantAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db, cache := setupIntegrationEnv(t)
	ctx := context.Background()
	if err := seeders.SeedAll(db); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	router := newAssistantRouter(cfg, db, cache, true)
	userRepo := repository.NewUserRepository(db, cache)

	type person struct {
		user         *model.User
		jwt, token   string
		tokenID      uuid.UUID
		note, secret string
	}
	addPerson := func(lineID, note, email, carrier string, amount float64) person {
		t.Helper()
		user, err := userRepo.CreateOrGetByLineID(ctx, lineID, "Name of "+lineID, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := userRepo.UpdateFields(ctx, lineID, map[string]any{"email": email, "carrier_code": carrier}); err != nil {
			t.Fatal(err)
		}
		p := person{user: user, jwt: mintTestJWT(t, cfg.JWTSecret, user), note: note, secret: email}
		rec := doJSONRequest(t, router, http.MethodGet, "/api/v1/categories", p.jwt, nil)
		var categories []model.Category
		if err := json.Unmarshal(rec.Body.Bytes(), &categories); err != nil {
			t.Fatalf("categories: %v: %s", err, rec.Body)
		}
		for _, category := range categories {
			if category.Type != model.TypeExpense {
				continue
			}
			rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/transactions", p.jwt, map[string]any{
				"type": 2, "category_id": category.ID, "amount": amount, "note": note, "date": user.Now().Format("2006-01-02"),
			})
			if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
				t.Fatalf("add transaction = %d: %s", rec.Code, rec.Body)
			}
			break
		}
		rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/tokens", p.jwt, map[string]any{"name": "Claude", "expires_in_days": 30})
		if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("create token = %d: %s", rec.Code, rec.Body)
		}
		var created dto.CreatedAPITokenResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		p.token, p.tokenID = created.Token, created.ID
		return p
	}
	alice := addPerson("U_alice", "alice-tea", "alice@example.com", "/ALICE12", 120)
	bob := addPerson("U_bob", "bob-coffee", "bob@example.com", "/BOB1234", 75)

	expect := func(what string, rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want {
			t.Errorf("%s = %d, want %d: %s", what, rec.Code, want, rec.Body)
		}
	}

	// Every tool answers from the token owner's data only, and leaves the private fields out.
	for name, args := range map[string]string{
		"list_transactions":           `{}`,
		"search_transactions":         `{"query":"coffee"}`,
		"get_monthly_analytics":       `{}`,
		"get_spending_trends":         `{}`,
		"get_budget_status":           `{}`,
		"list_recurring_transactions": `{}`,
		"list_categories":             `{}`,
	} {
		rec := callAssistant(router, alice.token, toolCall(name, args), nil)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, `"isError":true`) || strings.Contains(body, `"error"`) {
			t.Errorf("%s = %d: %s", name, rec.Code, body)
		}
		for _, private := range []string{bob.note, bob.user.ID.String(), alice.user.ID.String(), alice.secret, "ALICE12", "U_alice", "has_photo"} {
			if strings.Contains(body, private) {
				t.Errorf("%s reveals %q: %s", name, private, body)
			}
		}
	}
	list := callAssistant(router, alice.token, toolCall("list_transactions", `{}`), nil).Body.String()
	if !strings.Contains(list, alice.note) || !strings.Contains(list, `"total_expense":120`) {
		t.Errorf("own transactions are missing: %s", list)
	}

	// The two kinds of sign-in never work in each other's place.
	question := toolCall("list_categories", `{}`)
	expect("web sign-in on /mcp", callAssistant(router, alice.jwt, question, nil), http.StatusUnauthorized)
	expect("token on the web API", doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", alice.token, nil), http.StatusUnauthorized)
	expect("token creating a token", doJSONRequest(t, router, http.MethodPost, "/api/v1/tokens", alice.token, map[string]any{"name": "x", "expires_in_days": 30}), http.StatusUnauthorized)
	noToken := callAssistant(router, "", question, nil)
	expect("no token", noToken, http.StatusUnauthorized)
	if noToken.Header().Get("WWW-Authenticate") == "" {
		t.Error("401 lacks WWW-Authenticate")
	}
	expect("wrong token", callAssistant(router, alice.token+"x", question, nil), http.StatusUnauthorized)
	inURL := httptest.NewRecorder()
	router.ServeHTTP(inURL, httptest.NewRequest(http.MethodPost, "/mcp?access_token="+alice.token, strings.NewReader(question)))
	expect("token in the URL", inURL, http.StatusUnauthorized)

	// Other websites are refused, also when they arrange a matching Host header.
	expect("foreign origin", callAssistant(router, alice.token, question, map[string]string{"Origin": "https://evil.example"}), http.StatusForbidden)
	expect("rebound origin", callAssistant(router, alice.token, question, map[string]string{"Origin": "http://example.com"}), http.StatusForbidden)
	expect("oversized question", callAssistant(router, alice.token, strings.Repeat(" ", 65<<10)+question, nil), http.StatusRequestEntityTooLarge)
	get := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	get.Header.Set("Authorization", "Bearer "+alice.token)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, get)
	expect("GET", getRec, http.StatusMethodNotAllowed)

	// Only a hash is stored, the list never shows the token, and the last use is recorded.
	var stored model.APIToken
	if err := db.First(&stored, "id = ?", alice.tokenID).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.TokenHash, strings.TrimPrefix(alice.token, service.APITokenPrefix)) || stored.LastUsedAt == nil {
		t.Errorf("stored token = %+v", stored)
	}
	listed := doJSONRequest(t, router, http.MethodGet, "/api/v1/tokens", alice.jwt, nil).Body.String()
	if strings.Contains(listed, alice.token) || strings.Contains(listed, stored.TokenHash) || strings.Contains(listed, bob.tokenID.String()) {
		t.Errorf("token list reveals too much: %s", listed)
	}

	// Requests at the same moment cannot pass the limit together.
	var wg sync.WaitGroup
	for range 9 {
		wg.Go(func() {
			doJSONRequest(t, router, http.MethodPost, "/api/v1/tokens", bob.jwt, map[string]any{"name": "more", "expires_in_days": 30})
		})
	}
	wg.Wait()
	var count int64
	db.Model(&model.APIToken{}).Where("user_id = ?", bob.user.ID).Count(&count)
	if count != service.MaxAPITokensPerUser {
		t.Errorf("bob has %d tokens, want %d", count, service.MaxAPITokensPerUser)
	}

	// Nobody can revoke someone else's token; the owner's revocation works at once.
	revoke := "/api/v1/tokens/" + alice.tokenID.String()
	expect("revoke by another user", doJSONRequest(t, router, http.MethodDelete, revoke, bob.jwt, nil), http.StatusNotFound)
	expect("still valid", callAssistant(router, alice.token, question, nil), http.StatusOK)
	expect("revoke", doJSONRequest(t, router, http.MethodDelete, revoke, alice.jwt, nil), http.StatusNoContent)
	expect("revoked token", callAssistant(router, alice.token, question, nil), http.StatusUnauthorized)

	db.Model(&model.APIToken{}).Where("id = ?", bob.tokenID).Update("expires_at", time.Now().Add(-time.Minute))
	expect("expired token", callAssistant(router, bob.token, question, nil), http.StatusUnauthorized)
	db.Model(&model.APIToken{}).Where("id = ?", bob.tokenID).Update("expires_at", time.Now().Add(time.Hour))
	expect("valid again", callAssistant(router, bob.token, question, nil), http.StatusOK)
	expect("delete account", doJSONRequest(t, router, http.MethodDelete, "/api/v1/auth/me", bob.jwt, nil), http.StatusOK)
	expect("token of a deleted account", callAssistant(router, bob.token, question, nil), http.StatusUnauthorized)

	for _, secret := range []string{alice.token, bob.token, alice.note, bob.note} {
		if strings.Contains(logs.String(), secret) {
			t.Error("the logs contain a token or a transaction note")
		}
	}

	// Switched off, nothing of it exists.
	off := newAssistantRouter(cfg, db, cache, false)
	expect("/mcp when off", callAssistant(off, alice.token, question, nil), http.StatusNotFound)
	expect("tokens when off", doJSONRequest(t, off, http.MethodGet, "/api/v1/tokens", alice.jwt, nil), http.StatusNotFound)
}
