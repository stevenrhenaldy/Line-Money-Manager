package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
)

const (
	testOAuthIssuer = "https://money.example"
	testVerifier    = "a-verifier-that-is-at-least-43-characters-long-ok"
	testGoogleURI   = "https://oauth-redirect.googleusercontent.com/r/our-project"
)

type fakeOAuthStore struct {
	codes  map[string]*model.OAuthCode
	tokens *fakeAPITokenStore
}

func (f *fakeOAuthStore) CreateCode(_ context.Context, code *model.OAuthCode, _ time.Time) error {
	f.codes[code.CodeHash] = code
	return nil
}

func (f *fakeOAuthStore) TakeCode(_ context.Context, hash string) (*model.OAuthCode, error) {
	code, ok := f.codes[hash]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	delete(f.codes, hash)
	return code, nil
}

func (f *fakeOAuthStore) RenewConnection(_ context.Context, hash string, renew func(*model.APIToken) bool) error {
	token := f.tokens.token
	matches := func(saved *string) bool { return saved != nil && *saved == hash }
	if token == nil || (!matches(token.RefreshHash) && !matches(token.PreviousRefreshHash)) {
		return gorm.ErrRecordNotFound
	}
	if !renew(token) {
		f.tokens.token = nil
	}
	return nil
}

type listingTokenStore struct {
	*fakeAPITokenStore
	count int
}

func (l *listingTokenStore) ListByUser(context.Context, uuid.UUID) ([]model.APIToken, error) {
	return make([]model.APIToken, l.count), nil
}

type oauthFixture struct {
	*OAuthService
	store *listingTokenStore
	clock time.Time
}

func newOAuthFixture() *oauthFixture {
	tokens := &listingTokenStore{fakeAPITokenStore: &fakeAPITokenStore{}}
	f := &oauthFixture{store: tokens, clock: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)}
	f.OAuthService = newOAuthService(&fakeOAuthStore{codes: map[string]*model.OAuthCode{}, tokens: tokens.fakeAPITokenStore},
		tokens, "secret", testOAuthIssuer, testOAuthIssuer+"/mcp", []string{testGoogleURI})
	f.now = func() time.Time { return f.clock }
	return f
}

func (f *oauthFixture) request(t *testing.T, redirectURI string) dto.OAuthConnectRequest {
	t.Helper()
	client, err := f.Register(dto.OAuthRegisterRequest{ClientName: "Test app", RedirectURIs: []string{redirectURI}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(testVerifier))
	return dto.OAuthConnectRequest{
		ResponseType: "code", ClientID: client.ClientID, RedirectURI: redirectURI, State: "a b&c",
		CodeChallenge: base64.RawURLEncoding.EncodeToString(sum[:]), CodeChallengeMethod: "S256",
		Resource: testOAuthIssuer + "/mcp",
	}
}

func (f *oauthFixture) allow(t *testing.T, req dto.OAuthConnectRequest) string {
	t.Helper()
	target, err := f.Allow(context.Background(), uuid.New(), req)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(target, req.RedirectURI+"?") || u.Query().Get("state") != req.State || u.Query().Get("iss") != testOAuthIssuer {
		t.Fatalf("unexpected answer address %q", target)
	}
	return u.Query().Get("code")
}

func TestOAuthOnlyKnownAddressesMayConnect(t *testing.T) {
	f := newOAuthFixture()
	allowed := []string{
		claudeRedirectURI, chatGPTRedirectURI, "https://chatgpt.com/connector/oauth/abc_DEF-1", testGoogleURI,
		"http://localhost/callback", "http://127.0.0.1:3118/callback", "http://[::1]:9/cb",
	}
	for _, uri := range allowed {
		if _, err := f.Register(dto.OAuthRegisterRequest{RedirectURIs: []string{uri}}); err != nil {
			t.Errorf("%s refused: %v", uri, err)
		}
	}
	refused := []string{
		"", "https://evil.example/cb", claudeRedirectURI + "/", claudeRedirectURI + "?next=https://evil.example",
		"http://claude.ai/api/mcp/auth_callback", "https://claude.ai.evil.example/api/mcp/auth_callback",
		"https://claude.ai@evil.example/api/mcp/auth_callback", "https://chatgpt.com/connector/oauth/a/../../x",
		"https://chatgpt.com/connector/oauth/", "https://chatgpt.com/connector/oauth/a\n",
		"https://oauth-redirect.googleusercontent.com/r/someone-else",
		"http://localhost.evil.example/cb", "http://localhost@evil.example/cb", "http://127.0.0.1.evil.example/",
		"https://localhost/cb", "http://localhost/cb#x", "http://localhost/cb?x=1", "javascript:alert(1)", "http://0.0.0.0/cb",
		"http://localhost/" + strings.Repeat("a", maxRedirectURILength),
	}
	for _, uri := range refused {
		if _, err := f.Register(dto.OAuthRegisterRequest{RedirectURIs: []string{claudeRedirectURI, uri}}); !errors.Is(err, ErrOAuthRedirectNotAllowed) {
			t.Errorf("%q: got %v", uri, err)
		}
	}
	if _, err := f.Register(dto.OAuthRegisterRequest{}); !errors.Is(err, ErrOAuthRedirectNotAllowed) {
		t.Errorf("no address: got %v", err)
	}
}

func TestOAuthPreview(t *testing.T) {
	f := newOAuthFixture()
	names := map[string]string{
		claudeRedirectURI: "Claude", chatGPTRedirectURI: "ChatGPT", testGoogleURI: "Gemini", "http://localhost/callback": "Test app",
	}
	for uri, name := range names {
		preview, err := f.Preview(f.request(t, uri))
		if err != nil || preview.Name != name || preview.Local != strings.HasPrefix(uri, "http://") {
			t.Errorf("%s: got %+v, %v", uri, preview, err)
		}
	}

	local := f.request(t, "http://localhost/callback")
	local.RedirectURI = "http://localhost:51234/callback"
	if _, err := f.Preview(local); err != nil {
		t.Errorf("local apps may use any port: %v", err)
	}
	bad := map[string]func(*dto.OAuthConnectRequest){
		"other local path":     func(r *dto.OAuthConnectRequest) { r.RedirectURI = "http://localhost/other" },
		"unregistered address": func(r *dto.OAuthConnectRequest) { r.RedirectURI = claudeRedirectURI },
		"changed client":       func(r *dto.OAuthConnectRequest) { r.ClientID = "x" + r.ClientID },
		"no signature":         func(r *dto.OAuthConnectRequest) { r.ClientID, _, _ = strings.Cut(r.ClientID, ".") },
		"no client":            func(r *dto.OAuthConnectRequest) { r.ClientID = "" },
		"no challenge":         func(r *dto.OAuthConnectRequest) { r.CodeChallenge = "" },
		"plain challenge":      func(r *dto.OAuthConnectRequest) { r.CodeChallengeMethod = "plain" },
		"token response":       func(r *dto.OAuthConnectRequest) { r.ResponseType = "token" },
		"other resource":       func(r *dto.OAuthConnectRequest) { r.Resource = "https://other.example/mcp" },
		"huge state":           func(r *dto.OAuthConnectRequest) { r.State = strings.Repeat("a", maxOAuthStateLength+1) },
	}
	for name, change := range bad {
		req := f.request(t, "http://localhost/callback")
		change(&req)
		if _, err := f.Preview(req); err == nil {
			t.Errorf("%s was accepted", name)
		}
		if _, err := f.Allow(context.Background(), uuid.New(), req); err == nil {
			t.Errorf("%s was allowed", name)
		}
		if target, err := f.Deny(req); err == nil {
			t.Errorf("%s: deny leads to %q", name, target)
		}
	}
	other := newOAuthService(nil, nil, "another secret", testOAuthIssuer, testOAuthIssuer+"/mcp", nil)
	if _, err := other.Preview(f.request(t, claudeRedirectURI)); err == nil {
		t.Error("a client ID signed with another secret was accepted")
	}
}

func TestOAuthCodeExchange(t *testing.T) {
	ctx := context.Background()
	f := newOAuthFixture()
	req := f.request(t, claudeRedirectURI)
	resource := req.Resource

	tokens, err := f.Exchange(ctx, req.ClientID, f.allow(t, req), req.RedirectURI, testVerifier, resource)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tokens.AccessToken, APITokenPrefix) || !strings.HasPrefix(tokens.RefreshToken, oauthRefreshPrefix) || tokens.ExpiresIn != 3600 {
		t.Fatalf("unexpected tokens: %d seconds", tokens.ExpiresIn)
	}
	saved := f.store.token
	if saved.Name != "Claude" || saved.TokenHash != hashAPIToken(tokens.AccessToken) || *saved.RefreshHash != hashAPIToken(tokens.RefreshToken) {
		t.Fatalf("unexpected saved connection %q", saved.Name)
	}

	wrong := map[string]func(code string) error{
		"other client": func(code string) error {
			_, err := f.Exchange(ctx, f.request(t, claudeRedirectURI).ClientID, code, req.RedirectURI, testVerifier, resource)
			return err
		},
		"other address": func(code string) error {
			_, err := f.Exchange(ctx, req.ClientID, code, chatGPTRedirectURI, testVerifier, resource)
			return err
		},
		"other verifier": func(code string) error {
			_, err := f.Exchange(ctx, req.ClientID, code, req.RedirectURI, testVerifier+"x", resource)
			return err
		},
		"no verifier": func(code string) error {
			_, err := f.Exchange(ctx, req.ClientID, code, req.RedirectURI, "", resource)
			return err
		},
		"too late": func(code string) error {
			f.clock = f.clock.Add(oauthCodeTTL)
			_, err := f.Exchange(ctx, req.ClientID, code, req.RedirectURI, testVerifier, resource)
			return err
		},
	}
	for name, try := range wrong {
		code := f.allow(t, req)
		if err := try(code); !errors.Is(err, ErrInvalidOAuthGrant) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, err := f.Exchange(ctx, req.ClientID, code, req.RedirectURI, testVerifier, resource); !errors.Is(err, ErrInvalidOAuthGrant) {
			t.Errorf("%s: the code still works afterwards: %v", name, err)
		}
	}
	if _, err := f.Exchange(ctx, "nobody", "lmmc_x", req.RedirectURI, testVerifier, ""); !errors.Is(err, ErrInvalidOAuthClient) {
		t.Errorf("unknown client: got %v", err)
	}
	if _, err := f.Exchange(ctx, req.ClientID, "lmmc_x", req.RedirectURI, testVerifier, "https://other.example"); !errors.Is(err, ErrInvalidOAuthTarget) {
		t.Errorf("other resource: got %v", err)
	}

	f.store.count = MaxAPITokensPerUser
	if _, err := f.Allow(ctx, uuid.New(), req); !errors.Is(err, ErrAPITokenLimitReached) {
		t.Errorf("at the limit: got %v", err)
	}
}

func TestOAuthRefresh(t *testing.T) {
	ctx := context.Background()
	connect := func(t *testing.T, redirectURI string) (*oauthFixture, string, *dto.OAuthTokenResponse) {
		t.Helper()
		f := newOAuthFixture()
		req := f.request(t, redirectURI)
		tokens, err := f.Exchange(ctx, req.ClientID, f.allow(t, req), redirectURI, testVerifier, "")
		if err != nil {
			t.Fatal(err)
		}
		return f, req.ClientID, tokens
	}

	t.Run("renews both tokens and keeps the end date", func(t *testing.T) {
		f, client, first := connect(t, claudeRedirectURI)
		ends := f.store.token.ExpiresAt
		f.clock = f.clock.Add(time.Hour)
		second, err := f.Refresh(ctx, client, first.RefreshToken, "")
		if err != nil {
			t.Fatal(err)
		}
		if second.AccessToken == first.AccessToken || second.RefreshToken == first.RefreshToken || !f.store.token.ExpiresAt.Equal(ends) {
			t.Fatal("tokens were not replaced, or the connection was made longer")
		}
	})
	t.Run("a repeated renewal works for a moment", func(t *testing.T) {
		f, client, first := connect(t, claudeRedirectURI)
		if _, err := f.Refresh(ctx, client, first.RefreshToken, ""); err != nil {
			t.Fatal(err)
		}
		f.clock = f.clock.Add(oauthRefreshGrace)
		if _, err := f.Refresh(ctx, client, first.RefreshToken, ""); err != nil {
			t.Fatalf("within the grace time: %v", err)
		}
	})
	t.Run("an old refresh token ends the connection", func(t *testing.T) {
		f, client, first := connect(t, claudeRedirectURI)
		second, err := f.Refresh(ctx, client, first.RefreshToken, "")
		if err != nil {
			t.Fatal(err)
		}
		f.clock = f.clock.Add(oauthRefreshGrace + time.Second)
		for _, refresh := range []string{first.RefreshToken, second.RefreshToken} {
			if _, err := f.Refresh(ctx, client, refresh, ""); !errors.Is(err, ErrInvalidOAuthGrant) {
				t.Fatalf("got %v", err)
			}
		}
		if f.store.token != nil {
			t.Fatal("the connection still exists")
		}
	})
	t.Run("another client cannot use it", func(t *testing.T) {
		f, _, first := connect(t, claudeRedirectURI)
		other := f.request(t, claudeRedirectURI).ClientID
		if _, err := f.Refresh(ctx, other, first.RefreshToken, ""); !errors.Is(err, ErrInvalidOAuthGrant) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("ends after 90 days", func(t *testing.T) {
		f, client, first := connect(t, claudeRedirectURI)
		f.clock = f.store.token.ExpiresAt.Add(-time.Minute)
		last, err := f.Refresh(ctx, client, first.RefreshToken, "")
		if err != nil || last.ExpiresIn != 60 {
			t.Fatalf("got %+v, %v", last, err)
		}
		f.clock = f.clock.Add(time.Minute)
		if _, err := f.Refresh(ctx, client, last.RefreshToken, ""); !errors.Is(err, ErrInvalidOAuthGrant) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("Google keeps its refresh token", func(t *testing.T) {
		f, client, first := connect(t, testGoogleURI)
		for range 2 {
			f.clock = f.clock.Add(time.Hour)
			next, err := f.Refresh(ctx, client, first.RefreshToken, "")
			if err != nil || next.RefreshToken != first.RefreshToken || next.AccessToken == first.AccessToken {
				t.Fatalf("got %v", err)
			}
		}
	})
	t.Run("an access token is no refresh token", func(t *testing.T) {
		f, client, first := connect(t, claudeRedirectURI)
		if _, err := f.Refresh(ctx, client, first.AccessToken, ""); !errors.Is(err, ErrInvalidOAuthGrant) {
			t.Fatalf("got %v", err)
		}
	})
}
