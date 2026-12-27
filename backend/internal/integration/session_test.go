//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

func TestBrowserSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db, cache := setupIntegrationEnv(t)
	cfg.AppEnv = "production" // the cookie must be Secure there
	ctx := context.Background()
	if err := seeders.SeedAll(db); err != nil {
		t.Fatal(err)
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	authSvc := service.NewAuthService(cfg, userRepo)
	authSvc.SetSessionStore(repository.NewSessionRepository(cache))
	router := routes.NewRouter(routes.Dependencies{
		Config: cfg, DB: db, Cache: cache, UserChecker: userRepo,
		AuthCtrl:    controller.NewAuthController(cfg, authSvc, userRepo, refRepo),
		TxCtrl:      controller.NewTransactionController(service.NewTransactionService(txRepo, userRepo)),
		CatCtrl:     controller.NewCategoryController(service.NewCategoryService(refRepo)),
		ExportCtrl:  controller.NewExportController(service.NewExportService(nil, txRepo, userRepo)),
		WebhookCtrl: controller.NewWebhookController(cfg, nil),
	})
	user, err := userRepo.CreateOrGetByLineID(ctx, "U_session", "Owner", "")
	if err != nil {
		t.Fatal(err)
	}

	send := func(method, path, cookie, bearer string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "lmm_session", Value: cookie})
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	const sessionPath, logoutPath, mePath = "/api/v1/auth/session", "/api/v1/auth/logout", "/api/v1/auth/me"
	start := func() string {
		t.Helper()
		token, err := authSvc.StartSession(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	expectCleared := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		cookie := rec.Header().Get("Set-Cookie")
		for _, want := range []string{"lmm_session=;", "Path=/api/v1/auth", "Max-Age=0", "HttpOnly", "Secure", "SameSite=Strict"} {
			if !strings.Contains(cookie, want) {
				t.Errorf("Set-Cookie %q lacks %q", cookie, want)
			}
		}
	}

	token := start()
	rec := send(http.MethodPost, sessionPath, token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("resume = %d: %s", rec.Code, rec.Body.String())
	}
	var resp dto.LiffAuthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.User.ID != user.ID {
		t.Fatalf("resumed as %s, want %s", resp.User.ID, user.ID)
	}
	if rec := send(http.MethodGet, mePath, "", resp.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("new access token = %d", rec.Code)
	}

	// Redis holds only a hash of the token, and the session ends by itself.
	keys, err := cache.Client.Keys(ctx, "session:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("session keys = %v, %v", keys, err)
	}
	if strings.Contains(keys[0], token) {
		t.Fatal("the session token is stored in plain text")
	}
	if ttl := cache.Client.TTL(ctx, keys[0]).Val(); ttl <= 29*24*time.Hour || ttl > service.SessionTTL {
		t.Fatalf("session ttl = %v", ttl)
	}

	// Neither secret works in place of the other.
	if rec := send(http.MethodPost, sessionPath, resp.AccessToken, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("access token as cookie = %d", rec.Code)
	}
	if rec := send(http.MethodGet, mePath, token, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cookie as access token = %d", rec.Code)
	}
	if rec := send(http.MethodPost, sessionPath, "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie = %d", rec.Code)
	}

	// Signing out ends this session on the server, and only this one.
	other := start()
	rec = send(http.MethodPost, logoutPath, token, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", rec.Code)
	}
	expectCleared(rec)
	rec = send(http.MethodPost, sessionPath, token, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("resume after logout = %d", rec.Code)
	}
	expectCleared(rec)
	if rec := send(http.MethodPost, sessionPath, other, ""); rec.Code != http.StatusOK {
		t.Fatalf("other session = %d", rec.Code)
	}

	// A deleted account cannot come back through an old session.
	if rec := send(http.MethodDelete, mePath, other, resp.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("delete account = %d: %s", rec.Code, rec.Body.String())
	} else {
		expectCleared(rec)
	}
	if rec := send(http.MethodPost, sessionPath, other, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("resume after account deletion = %d", rec.Code)
	}
}
