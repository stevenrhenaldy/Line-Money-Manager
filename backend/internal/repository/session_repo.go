package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
)

const sessionKeyPrefix = "session:"

// ErrSessionStoreUnavailable means there is no Redis to keep sessions in.
var ErrSessionStoreUnavailable = errors.New("session store is not available")

// SessionRepository keeps browser sessions in Redis under a hash of their token, so reading
// Redis is not enough to sign in as someone.
type SessionRepository struct {
	cache *database.Cache
}

func NewSessionRepository(cache *database.Cache) *SessionRepository {
	return &SessionRepository{cache: cache}
}

func (r *SessionRepository) Save(ctx context.Context, tokenHash string, userID uuid.UUID, ttl time.Duration) error {
	if !r.available() {
		return ErrSessionStoreUnavailable
	}
	return r.cache.Client.Set(ctx, sessionKeyPrefix+tokenHash, userID.String(), ttl).Err()
}

// FindUserID returns uuid.Nil when the session does not exist or has expired.
func (r *SessionRepository) FindUserID(ctx context.Context, tokenHash string) (uuid.UUID, error) {
	if !r.available() {
		return uuid.Nil, nil
	}
	value, err := r.cache.Client.Get(ctx, sessionKeyPrefix+tokenHash).Result()
	if errors.Is(err, redis.Nil) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(value)
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash string) error {
	if !r.available() {
		return nil
	}
	return r.cache.Client.Del(ctx, sessionKeyPrefix+tokenHash).Err()
}

func (r *SessionRepository) available() bool {
	return r.cache != nil && r.cache.Client != nil
}
