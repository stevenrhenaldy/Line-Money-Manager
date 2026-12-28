package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"gorm.io/gorm"
)

const (
	// OAuthScope is the only access there is: reading.
	OAuthScope = "spending:read"

	oauthCodePrefix    = "lmmc_"
	oauthRefreshPrefix = "lmmr_"

	oauthCodeTTL   = time.Minute
	oauthAccessTTL = time.Hour
	// oauthConnectionTTL is when people have to allow the assistant again.
	oauthConnectionTTL = 90 * 24 * time.Hour
	// oauthRefreshGrace lets an assistant repeat a renewal whose answer got lost. Later use of an
	// old refresh token means that someone copied it.
	oauthRefreshGrace = time.Minute

	maxOAuthStateLength = 4096
)

var (
	ErrOAuthRedirectNotAllowed = errors.New("this assistant is not allowed to connect")
	ErrInvalidOAuthRequest     = errors.New("invalid connection request, start again from the assistant")
	ErrInvalidOAuthClient      = errors.New("unknown client_id, register again")
	ErrInvalidOAuthGrant       = errors.New("the code or refresh token is invalid, expired or already used")
	ErrInvalidOAuthTarget      = errors.New("unknown resource")

	codeChallengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	codeVerifierPattern  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

type oauthStore interface {
	CreateCode(ctx context.Context, code *model.OAuthCode, now time.Time) error
	TakeCode(ctx context.Context, codeHash string) (*model.OAuthCode, error)
	RenewConnection(ctx context.Context, refreshHash string, renew func(*model.APIToken) bool) error
}

// OAuthService lets people connect an assistant by signing in and tapping Allow. A connection is
// kept as an API token, so it shares the list, the limit and Revoke with pasted tokens.
type OAuthService struct {
	store    oauthStore
	tokens   apiTokenStore
	clients  *oauthClients
	issuer   string
	resource string
	now      func() time.Time
}

// NewOAuthService takes the public address of the app and the address assistants connect to.
func NewOAuthService(
	store *repository.OAuthRepository, tokens *repository.APITokenRepository,
	secret, issuer, resource string, extraRedirectURIs []string,
) *OAuthService {
	return newOAuthService(store, tokens, secret, issuer, resource, extraRedirectURIs)
}

func newOAuthService(
	store oauthStore, tokens apiTokenStore, secret, issuer, resource string, extraRedirectURIs []string,
) *OAuthService {
	return &OAuthService{
		store:    store,
		tokens:   tokens,
		clients:  newOAuthClients(secret, extraRedirectURIs),
		issuer:   issuer,
		resource: resource,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (s *OAuthService) Issuer() string   { return s.issuer }
func (s *OAuthService) Resource() string { return s.resource }

// Register gives an assistant its client ID. There is no client secret; PKCE takes its place.
func (s *OAuthService) Register(req dto.OAuthRegisterRequest) (*dto.OAuthRegisterResponse, error) {
	clientID, err := s.clients.register(req.ClientName, req.RedirectURIs)
	if err != nil {
		return nil, err
	}
	return &dto.OAuthRegisterResponse{
		ClientID:                clientID,
		ClientName:              cleanClientName(req.ClientName),
		RedirectURIs:            req.RedirectURIs,
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
		Scope:                   OAuthScope,
	}, nil
}

// Preview checks a request and says who is asking.
func (s *OAuthService) Preview(req dto.OAuthConnectRequest) (*dto.OAuthPreviewResponse, error) {
	client, err := s.clients.parse(req.ClientID)
	if err != nil || !s.clients.accepts(client, req.RedirectURI) {
		return nil, ErrOAuthRedirectNotAllowed
	}
	if req.ResponseType != "code" ||
		req.CodeChallengeMethod != "S256" ||
		!codeChallengePattern.MatchString(req.CodeChallenge) ||
		len(req.State) > maxOAuthStateLength ||
		!s.isOurResource(req.Resource) {
		return nil, ErrInvalidOAuthRequest
	}
	return &dto.OAuthPreviewResponse{
		Name:  client.displayName(req.RedirectURI),
		Local: isLoopbackRedirect(req.RedirectURI),
	}, nil
}

// Allow returns the address that takes the user back to the assistant with a one-time code.
func (s *OAuthService) Allow(ctx context.Context, userID uuid.UUID, req dto.OAuthConnectRequest) (string, error) {
	preview, err := s.Preview(req)
	if err != nil {
		return "", err
	}
	// Create checks this again; here people can still be told.
	existing, err := s.tokens.ListByUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if len(existing) >= MaxAPITokensPerUser {
		return "", ErrAPITokenLimitReached
	}
	secret, err := newSecret(oauthCodePrefix)
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.store.CreateCode(ctx, &model.OAuthCode{
		CodeHash:      hashAPIToken(secret),
		UserID:        userID,
		ClientHash:    hashAPIToken(req.ClientID),
		ClientName:    preview.Name,
		RedirectURI:   req.RedirectURI,
		CodeChallenge: req.CodeChallenge,
		ExpiresAt:     now.Add(oauthCodeTTL),
	}, now)
	if err != nil {
		return "", err
	}
	return s.answerURL(req, "code", secret)
}

// Deny returns the address that tells the assistant that the user said no.
func (s *OAuthService) Deny(req dto.OAuthConnectRequest) (string, error) {
	if _, err := s.Preview(req); err != nil {
		return "", err
	}
	return s.answerURL(req, "error", "access_denied")
}

func (s *OAuthService) answerURL(req dto.OAuthConnectRequest, key, value string) (string, error) {
	u, err := url.Parse(req.RedirectURI)
	if err != nil {
		return "", ErrInvalidOAuthRequest
	}
	query := u.Query()
	query.Set(key, value)
	// Lets the assistant notice an answer that came from another server.
	query.Set("iss", s.issuer)
	if req.State != "" {
		query.Set("state", req.State)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// Exchange trades a one-time code for the first tokens.
func (s *OAuthService) Exchange(
	ctx context.Context, clientID, code, redirectURI, verifier, resource string,
) (*dto.OAuthTokenResponse, error) {
	if _, err := s.clients.parse(clientID); err != nil {
		return nil, ErrInvalidOAuthClient
	}
	if !s.isOurResource(resource) {
		return nil, ErrInvalidOAuthTarget
	}
	if !strings.HasPrefix(code, oauthCodePrefix) {
		return nil, ErrInvalidOAuthGrant
	}
	saved, err := s.store.TakeCode(ctx, hashAPIToken(code))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidOAuthGrant
	}
	if err != nil {
		return nil, fmt.Errorf("take oauth code: %w", err)
	}
	now := s.now()
	clientHash := hashAPIToken(clientID)
	if !now.Before(saved.ExpiresAt) ||
		saved.ClientHash != clientHash ||
		saved.RedirectURI != redirectURI ||
		!matchesChallenge(verifier, saved.CodeChallenge) {
		return nil, ErrInvalidOAuthGrant
	}

	token := model.APIToken{
		UserID:     saved.UserID,
		Name:       saved.ClientName,
		CreatedAt:  now,
		ExpiresAt:  now.Add(oauthConnectionTTL),
		ClientHash: &clientHash,
	}
	refresh, err := newSecret(oauthRefreshPrefix)
	if err != nil {
		return nil, err
	}
	access, err := newSecret(APITokenPrefix)
	if err != nil {
		return nil, err
	}
	setSecrets(&token, access, refresh, now)
	err = s.tokens.Create(ctx, &token, MaxAPITokensPerUser)
	if errors.Is(err, repository.ErrAPITokenLimit) || errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidOAuthGrant
	}
	if err != nil {
		return nil, fmt.Errorf("save oauth connection: %w", err)
	}
	return tokenResponse(&token, access, refresh, now), nil
}

// Refresh replaces the access token, and the refresh token with it.
func (s *OAuthService) Refresh(ctx context.Context, clientID, refresh, resource string) (*dto.OAuthTokenResponse, error) {
	client, err := s.clients.parse(clientID)
	if err != nil {
		return nil, ErrInvalidOAuthClient
	}
	if !s.isOurResource(resource) {
		return nil, ErrInvalidOAuthTarget
	}
	if !strings.HasPrefix(refresh, oauthRefreshPrefix) {
		return nil, ErrInvalidOAuthGrant
	}
	access, err := newSecret(APITokenPrefix)
	if err != nil {
		return nil, err
	}
	next := refresh
	if !client.keepsRefreshToken() {
		if next, err = newSecret(oauthRefreshPrefix); err != nil {
			return nil, err
		}
	}

	now := s.now()
	presented, clientHash := hashAPIToken(refresh), hashAPIToken(clientID)
	var response *dto.OAuthTokenResponse
	err = s.store.RenewConnection(ctx, presented, func(token *model.APIToken) bool {
		if token.ClientHash == nil || *token.ClientHash != clientHash || !now.Before(token.ExpiresAt) {
			return false
		}
		isCurrent := token.RefreshHash != nil && *token.RefreshHash == presented
		if !isCurrent && (token.RefreshedAt == nil || now.Sub(*token.RefreshedAt) > oauthRefreshGrace) {
			return false
		}
		setSecrets(token, access, next, now)
		response = tokenResponse(token, access, next, now)
		return true
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("renew oauth connection: %w", err)
	}
	if err != nil || response == nil {
		return nil, ErrInvalidOAuthGrant
	}
	return response, nil
}

// isOurResource allows a missing resource, because there is only one it could mean.
func (s *OAuthService) isOurResource(resource string) bool {
	return resource == "" || strings.TrimSuffix(resource, "/") == s.resource
}

func setSecrets(token *model.APIToken, access, refresh string, now time.Time) {
	accessEnds := now.Add(oauthAccessTTL)
	if accessEnds.After(token.ExpiresAt) {
		accessEnds = token.ExpiresAt
	}
	token.TokenHash = hashAPIToken(access)
	token.AccessExpiresAt = &accessEnds
	refreshHash := hashAPIToken(refresh)
	if token.RefreshHash == nil || *token.RefreshHash != refreshHash {
		token.PreviousRefreshHash = token.RefreshHash
		token.RefreshHash = &refreshHash
		token.RefreshedAt = &now
	}
}

func tokenResponse(token *model.APIToken, access, refresh string, now time.Time) *dto.OAuthTokenResponse {
	return &dto.OAuthTokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int64(token.AccessExpiresAt.Sub(now).Seconds()),
		RefreshToken: refresh,
		Scope:        OAuthScope,
	}
}

// matchesChallenge is PKCE: only the assistant that started the sign-in knows the verifier.
func matchesChallenge(verifier, challenge string) bool {
	if !codeVerifierPattern.MatchString(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}
