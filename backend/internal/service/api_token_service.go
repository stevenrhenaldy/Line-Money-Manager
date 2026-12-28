package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"gorm.io/gorm"
)

const (
	// APITokenPrefix lets people and secret scanners recognise a leaked token.
	APITokenPrefix = "lmm_"
	// MaxAPITokensPerUser counts expired tokens too, until the user removes them.
	MaxAPITokensPerUser = 5

	maxAPITokenNameRunes = 50
	apiTokenBytes        = 32
	// apiTokenUseInterval limits how often a busy assistant causes a database write.
	apiTokenUseInterval = time.Minute
)

// APITokenLifetimes are the choices, in days. A token that never ends is not offered.
var APITokenLifetimes = []int{30, 90, 365}

var (
	ErrInvalidAPIToken         = errors.New("invalid or expired access token")
	ErrInvalidAPITokenName     = errors.New("invalid token name, must be 1 to 50 characters")
	ErrInvalidAPITokenLifetime = errors.New("invalid expires_in_days, must be 30, 90 or 365")
	ErrAPITokenLimitReached    = errors.New("token limit reached, revoke one first")
)

type apiTokenStore interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]model.APIToken, error)
	Create(ctx context.Context, token *model.APIToken, limit int64) error
	DeleteByIDAndUser(ctx context.Context, id, userID uuid.UUID) (int64, error)
	FindActiveByHash(ctx context.Context, tokenHash string, now time.Time) (*model.APIToken, error)
	SetLastUsed(ctx context.Context, id uuid.UUID, at time.Time) error
}

// APITokenService manages the access tokens AI assistants use to read a user's data.
type APITokenService struct {
	tokens apiTokenStore
}

func NewAPITokenService(tokens *repository.APITokenRepository) *APITokenService {
	return &APITokenService{tokens: tokens}
}

func (s *APITokenService) List(ctx context.Context, userID uuid.UUID) ([]dto.APITokenItem, error) {
	tokens, err := s.tokens.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]dto.APITokenItem, 0, len(tokens))
	for _, token := range tokens {
		items = append(items, toAPITokenItem(token))
	}
	return items, nil
}

// Create returns the new token. It cannot be shown again, because only its hash is kept.
func (s *APITokenService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateAPITokenRequest) (*dto.CreatedAPITokenResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxAPITokenNameRunes || strings.ContainsFunc(name, unicode.IsControl) {
		return nil, ErrInvalidAPITokenName
	}
	if !slices.Contains(APITokenLifetimes, req.ExpiresInDays) {
		return nil, ErrInvalidAPITokenLifetime
	}
	secret, err := newSecret(APITokenPrefix)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	token := model.APIToken{
		UserID:    userID,
		Name:      name,
		TokenHash: hashAPIToken(secret),
		CreatedAt: now,
		ExpiresAt: now.AddDate(0, 0, req.ExpiresInDays),
	}
	err = s.tokens.Create(ctx, &token, MaxAPITokensPerUser)
	if errors.Is(err, repository.ErrAPITokenLimit) {
		return nil, ErrAPITokenLimitReached
	}
	if err != nil {
		return nil, err
	}
	return &dto.CreatedAPITokenResponse{APITokenItem: toAPITokenItem(token), Token: secret}, nil
}

// Revoke makes the token useless at once.
func (s *APITokenService) Revoke(ctx context.Context, userID, tokenID uuid.UUID) error {
	rows, err := s.tokens.DeleteByIDAndUser(ctx, tokenID, userID)
	if err != nil {
		return err
	}
	if rows == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Authenticate returns the owner of a token, or ErrInvalidAPIToken.
func (s *APITokenService) Authenticate(ctx context.Context, secret string) (uuid.UUID, error) {
	if !strings.HasPrefix(secret, APITokenPrefix) {
		return uuid.Nil, ErrInvalidAPIToken
	}
	now := time.Now().UTC()
	token, err := s.tokens.FindActiveByHash(ctx, hashAPIToken(secret), now)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, ErrInvalidAPIToken
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find api token: %w", err)
	}
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) >= apiTokenUseInterval {
		// Only shown in Settings, so a failure must not refuse the assistant.
		if err := s.tokens.SetLastUsed(ctx, token.ID, now); err != nil {
			slog.Warn("could not record api token use", "token_id", token.ID, "error", err)
		}
	}
	return token.UserID, nil
}

func newSecret(prefix string) (string, error) {
	raw := make([]byte, apiTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("create secret: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// hashAPIToken needs no slow password hash: 32 random bytes cannot be guessed.
func hashAPIToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func toAPITokenItem(token model.APIToken) dto.APITokenItem {
	return dto.APITokenItem{
		ID:         token.ID,
		Name:       token.Name,
		CreatedAt:  token.CreatedAt,
		ExpiresAt:  token.ExpiresAt,
		LastUsedAt: token.LastUsedAt,
	}
}
