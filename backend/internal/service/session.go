package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"gorm.io/gorm"
)

const (
	// SessionTTL is how long a browser stays signed in after a LINE login. It is not extended by
	// use, so everyone signs in with LINE again at least this often.
	SessionTTL = 30 * 24 * time.Hour

	sessionTokenBytes = 32
)

// ErrNoSession means the browser has to sign in with LINE.
var ErrNoSession = errors.New("no active session")

type sessionStore interface {
	Save(ctx context.Context, tokenHash string, userID uuid.UUID, ttl time.Duration) error
	FindUserID(ctx context.Context, tokenHash string) (uuid.UUID, error)
	Delete(ctx context.Context, tokenHash string) error
}

// SetSessionStore lets browsers stay signed in. Without it every visit needs a LINE login.
func (s *AuthService) SetSessionStore(store sessionStore) {
	s.sessions = store
}

// StartSession returns the secret token of a new session, for the browser's cookie.
func (s *AuthService) StartSession(ctx context.Context, userID uuid.UUID) (string, error) {
	if s.sessions == nil {
		return "", ErrNoSession
	}
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("create session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.sessions.Save(ctx, hashSessionToken(token), userID, SessionTTL); err != nil {
		return "", fmt.Errorf("save session: %w", err)
	}
	return token, nil
}

// ResumeSession issues a new access token for a session that is still active.
func (s *AuthService) ResumeSession(ctx context.Context, token string) (*dto.LiffAuthResponse, error) {
	if s.sessions == nil || token == "" {
		return nil, ErrNoSession
	}
	userID, err := s.sessions.FindUserID(ctx, hashSessionToken(token))
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	if userID == uuid.Nil {
		return nil, ErrNoSession
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoSession // the account was deleted
	}
	if err != nil {
		return nil, err
	}
	return s.newAuthResponse(user)
}

// EndSession makes the token useless, also for anyone who copied it.
func (s *AuthService) EndSession(ctx context.Context, token string) error {
	if s.sessions == nil || token == "" {
		return nil
	}
	return s.sessions.Delete(ctx, hashSessionToken(token))
}

func hashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
