package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"gorm.io/gorm"
)

type fakeAPITokenStore struct {
	apiTokenStore
	token      *model.APIToken
	createErr  error
	findErr    error
	touchErr   error
	touchCount int
}

func (f *fakeAPITokenStore) Create(_ context.Context, token *model.APIToken, _ int64) error {
	if f.createErr != nil {
		return f.createErr
	}
	token.ID = uuid.New()
	f.token = token
	return nil
}

func (f *fakeAPITokenStore) FindActiveByHash(_ context.Context, hash string, now time.Time) (*model.APIToken, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if f.token == nil || f.token.TokenHash != hash || !f.token.ExpiresAt.After(now) {
		return nil, gorm.ErrRecordNotFound
	}
	return f.token, nil
}

func (f *fakeAPITokenStore) SetLastUsed(_ context.Context, _ uuid.UUID, at time.Time) error {
	f.touchCount++
	if f.touchErr != nil {
		return f.touchErr
	}
	f.token.LastUsedAt = &at
	return nil
}

func TestAPITokenCreateAndAuthenticate(t *testing.T) {
	ctx := context.Background()
	store := &fakeAPITokenStore{}
	svc := &APITokenService{tokens: store}
	userID := uuid.New()

	created, err := svc.Create(ctx, userID, dto.CreateAPITokenRequest{Name: "  Claude ", ExpiresInDays: 90})
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "Claude" || !strings.HasPrefix(created.Token, APITokenPrefix) || len(created.Token) != len(APITokenPrefix)+43 {
		t.Fatalf("unexpected token: name %q, length %d", created.Name, len(created.Token))
	}
	if strings.Contains(store.token.TokenHash, created.Token) || len(store.token.TokenHash) != 64 {
		t.Fatal("the token must be stored as a hash")
	}
	if days := time.Until(created.ExpiresAt).Hours() / 24; days < 89 || days > 91 {
		t.Fatalf("expires in %.1f days", days)
	}

	for range 3 {
		got, err := svc.Authenticate(ctx, created.Token)
		if err != nil || got != userID {
			t.Fatalf("Authenticate = %v, %v", got, err)
		}
	}
	if store.touchCount != 1 {
		t.Fatalf("last use written %d times within a minute, want 1", store.touchCount)
	}

	// Not being able to record the use does not lock the assistant out.
	store.token.LastUsedAt = nil
	store.touchErr = errors.New("database is read-only")
	if _, err := svc.Authenticate(ctx, created.Token); err != nil {
		t.Fatalf("Authenticate with failing touch: %v", err)
	}

	for _, bad := range []string{"", "lmm_", created.Token + "x", strings.TrimPrefix(created.Token, APITokenPrefix), store.token.TokenHash} {
		if _, err := svc.Authenticate(ctx, bad); !errors.Is(err, ErrInvalidAPIToken) {
			t.Errorf("Authenticate(bad token) = %v", err)
		}
	}
	store.token.ExpiresAt = time.Now().Add(-time.Second)
	if _, err := svc.Authenticate(ctx, created.Token); !errors.Is(err, ErrInvalidAPIToken) {
		t.Errorf("expired token = %v", err)
	}
	// A database problem must not look like a bad token.
	store.findErr = errors.New("connection lost")
	if _, err := svc.Authenticate(ctx, created.Token); err == nil || errors.Is(err, ErrInvalidAPIToken) {
		t.Errorf("database error = %v", err)
	}
}

func TestAPITokenCreateRejects(t *testing.T) {
	tests := []struct {
		name string
		req  dto.CreateAPITokenRequest
		err  error
		want error
	}{
		{"blank name", dto.CreateAPITokenRequest{Name: "  ", ExpiresInDays: 30}, nil, ErrInvalidAPITokenName},
		{"long name", dto.CreateAPITokenRequest{Name: strings.Repeat("名", 51), ExpiresInDays: 30}, nil, ErrInvalidAPITokenName},
		{"control character", dto.CreateAPITokenRequest{Name: "a\nb", ExpiresInDays: 30}, nil, ErrInvalidAPITokenName},
		{"no end", dto.CreateAPITokenRequest{Name: "a", ExpiresInDays: 0}, nil, ErrInvalidAPITokenLifetime},
		{"too long", dto.CreateAPITokenRequest{Name: "a", ExpiresInDays: 3650}, nil, ErrInvalidAPITokenLifetime},
		{"limit", dto.CreateAPITokenRequest{Name: strings.Repeat("名", 50), ExpiresInDays: 365}, repository.ErrAPITokenLimit, ErrAPITokenLimitReached},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &APITokenService{tokens: &fakeAPITokenStore{createErr: tt.err}}
			if _, err := svc.Create(context.Background(), uuid.New(), tt.req); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
