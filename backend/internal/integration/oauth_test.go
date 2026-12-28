//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
)

const (
	testIssuer     = "https://money.example"
	claudeCallback = "https://claude.ai/api/mcp/auth_callback"
	pkceVerifier   = "integration-verifier-with-more-than-43-characters"
	listToolsBody  = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
)

func TestAssistantSignIn(t *testing.T) {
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
	user, err := userRepo.CreateOrGetByLineID(ctx, "U_oauth", "Owner", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := userRepo.CreateOrGetByLineID(ctx, "U_other", "Other", "")
	if err != nil {
		t.Fatal(err)
	}
	jwt, otherJWT := mintTestJWT(t, cfg.JWTSecret, user), mintTestJWT(t, cfg.JWTSecret, other)

	var secrets []string
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	postForm := func(values map[string]string) *httptest.ResponseRecorder {
		form := url.Values{}
		for key, value := range values {
			form.Set(key, value)
		}
		req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	register := func() string {
		t.Helper()
		body := decode(doJSONRequest(t, router, http.MethodPost, "/oauth/register", "", map[string]any{
			"client_name": "Claude", "redirect_uris": []string{claudeCallback},
			"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"},
		}), http.StatusCreated)
		return body["client_id"].(string)
	}
	sum := sha256.Sum256([]byte(pkceVerifier))
	connect := func(clientID string) map[string]any {
		return map[string]any{
			"response_type": "code", "client_id": clientID, "redirect_uri": claudeCallback, "state": "s-1",
			"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256",
			"resource": testIssuer + "/mcp",
		}
	}
	allow := func(clientID, jwt string) string {
		t.Helper()
		body := connect(clientID)
		body["allow"] = true
		answer := decode(doJSONRequest(t, router, http.MethodPost, "/api/v1/oauth/decision", jwt, body), http.StatusOK)
		target, err := url.Parse(answer["redirect_url"].(string))
		if err != nil || !strings.HasPrefix(target.String(), claudeCallback+"?") {
			t.Fatalf("leads to %v, %v", target, err)
		}
		code := target.Query().Get("code")
		secrets = append(secrets, code)
		return code
	}
	exchange := func(clientID, code string) *httptest.ResponseRecorder {
		return postForm(map[string]string{
			"grant_type": "authorization_code", "client_id": clientID, "code": code, "redirect_uri": claudeCallback,
			"code_verifier": pkceVerifier, "resource": testIssuer + "/mcp",
		})
	}
	refresh := func(clientID, token string) *httptest.ResponseRecorder {
		return postForm(map[string]string{"grant_type": "refresh_token", "client_id": clientID, "refresh_token": token})
	}

	// An assistant finds everything from the first refusal.
	challenge := callAssistant(router, "", listToolsBody, nil)
	metadataURL := testIssuer + "/.well-known/oauth-protected-resource/mcp"
	if header := challenge.Header().Get("WWW-Authenticate"); challenge.Code != http.StatusUnauthorized || !strings.Contains(header, `resource_metadata="`+metadataURL+`"`) {
		t.Fatalf("challenge = %d %q", challenge.Code, header)
	}
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		if body := decode(get(path), http.StatusOK); body["resource"] != testIssuer+"/mcp" {
			t.Fatalf("resource = %v", body["resource"])
		}
	}
	server := decode(get("/.well-known/oauth-authorization-server"), http.StatusOK)
	if server["issuer"] != testIssuer || server["registration_endpoint"] != testIssuer+"/oauth/register" {
		t.Fatalf("server metadata = %v", server)
	}
	if rec := get("/.well-known/openid-configuration"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown metadata = %d", rec.Code)
	}
	if rec := get("/oauth/authorize?state=a%23b&client_id=x"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/#/connect?client_id=x&state=a%23b" {
		t.Fatalf("authorize = %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Strangers cannot register, and nobody can approve without being signed in.
	rec := doJSONRequest(t, router, http.MethodPost, "/oauth/register", "", map[string]any{"redirect_uris": []string{"https://evil.example/cb?secret=1"}})
	if body := decode(rec, http.StatusBadRequest); body["error"] != "invalid_redirect_uri" {
		t.Fatalf("stranger: %v", body)
	}
	client := register()
	for _, path := range []string{"/api/v1/oauth/preview", "/api/v1/oauth/decision"} {
		if rec := doJSONRequest(t, router, http.MethodPost, path, "", connect(client)); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without sign-in = %d", path, rec.Code)
		}
	}
	if body := decode(doJSONRequest(t, router, http.MethodPost, "/api/v1/oauth/preview", jwt, connect(client)), http.StatusOK); body["name"] != "Claude" {
		t.Fatalf("preview = %v", body)
	}
	denied := decode(doJSONRequest(t, router, http.MethodPost, "/api/v1/oauth/decision", jwt, connect(client)), http.StatusOK)
	if target := denied["redirect_url"].(string); !strings.Contains(target, "error=access_denied") || strings.Contains(target, "code=") {
		t.Fatalf("without allow the answer must be no: %q", target)
	}

	// A code sent twice at the same moment works once.
	code := allow(client, jwt)
	answers := make([]*httptest.ResponseRecorder, 6)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() { answers[i] = exchange(client, code) })
	}
	wg.Wait()
	var tokens map[string]any
	for _, answer := range answers {
		if answer.Code == http.StatusOK {
			if tokens != nil {
				t.Fatal("one code gave two connections")
			}
			tokens = decode(answer, http.StatusOK)
			if answer.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("tokens may be cached")
			}
		}
	}
	if tokens == nil {
		t.Fatalf("no tokens: %s", answers[0].Body)
	}
	access, renewal := tokens["access_token"].(string), tokens["refresh_token"].(string)
	secrets = append(secrets, access, renewal)

	if rec := callAssistant(router, access, listToolsBody, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "list_transactions") {
		t.Fatalf("tools = %d: %s", rec.Code, rec.Body)
	}
	if rec := callAssistant(router, renewal, listToolsBody, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh token on /mcp = %d", rec.Code)
	}
	if rec := doJSONRequest(t, router, http.MethodGet, "/api/v1/transactions", access, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("access token on the app's API = %d", rec.Code)
	}

	// The access token ends on its own, and a renewal replaces it.
	if err := db.Model(&model.APIToken{}).Where("user_id = ?", user.ID).Update("access_expires_at", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if rec := callAssistant(router, access, listToolsBody, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("ended access token = %d", rec.Code)
	}
	if body := decode(refresh(register(), "lmmr_unknown"), http.StatusBadRequest); body["error"] != "invalid_grant" {
		t.Fatalf("unknown refresh token: %v", body)
	}
	renewed := decode(refresh(client, renewal), http.StatusOK)
	access = renewed["access_token"].(string)
	secrets = append(secrets, access, renewed["refresh_token"].(string))
	if rec := callAssistant(router, access, listToolsBody, nil); rec.Code != http.StatusOK {
		t.Fatalf("renewed access token = %d", rec.Code)
	}

	// Only the owner sees and revokes it.
	var items []map[string]any
	list := doJSONRequest(t, router, http.MethodGet, "/api/v1/tokens", jwt, nil)
	if err := json.Unmarshal(list.Body.Bytes(), &items); err != nil || len(items) != 1 || items[0]["name"] != "Claude" {
		t.Fatalf("list = %s, %v", list.Body, err)
	}
	path := "/api/v1/tokens/" + items[0]["id"].(string)
	if rec := doJSONRequest(t, router, http.MethodDelete, path, otherJWT, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("another user revokes = %d", rec.Code)
	}
	if rec := doJSONRequest(t, router, http.MethodDelete, path, jwt, nil); rec.Code >= 300 {
		t.Fatalf("revoke = %d", rec.Code)
	}
	if rec := callAssistant(router, access, listToolsBody, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked = %d", rec.Code)
	}
	if rec := refresh(client, renewed["refresh_token"].(string)); rec.Code != http.StatusBadRequest {
		t.Fatalf("refresh after revoke = %d", rec.Code)
	}

	// A copied refresh token used later ends the connection for the thief too.
	stolen := decode(exchange(client, allow(client, otherJWT)), http.StatusOK)
	latest := decode(refresh(client, stolen["refresh_token"].(string)), http.StatusOK)
	secrets = append(secrets, stolen["refresh_token"].(string), latest["refresh_token"].(string))
	if err := db.Model(&model.APIToken{}).Where("user_id = ?", other.ID).Update("refreshed_at", time.Now().Add(-2*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if rec := refresh(client, stolen["refresh_token"].(string)); rec.Code != http.StatusBadRequest {
		t.Fatalf("reuse = %d", rec.Code)
	}
	if rec := callAssistant(router, latest["access_token"].(string), listToolsBody, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("after reuse = %d", rec.Code)
	}

	// Unused codes go with their account.
	pending := allow(client, otherJWT)
	if err := db.Exec("DELETE FROM users WHERE id = ?", other.ID).Error; err != nil {
		t.Fatal(err)
	}
	if rec := exchange(client, pending); rec.Code != http.StatusBadRequest {
		t.Fatalf("code of a deleted account = %d", rec.Code)
	}

	for _, secret := range append(secrets, "secret=1", client) {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("a secret starting with %.6q is in the logs", secret)
		}
	}
	if !strings.Contains(logs.String(), "https://evil.example/cb") {
		t.Fatal("the owner cannot see which address was refused")
	}

	off := newAssistantRouter(cfg, db, cache, false)
	for _, path := range []string{"/.well-known/oauth-authorization-server", "/oauth/authorize"} {
		rec := httptest.NewRecorder()
		off.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s while switched off = %d", path, rec.Code)
		}
	}
}
