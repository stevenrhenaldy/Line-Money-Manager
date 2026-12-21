package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
)

// ErrEmailCodesUnavailable is returned when Redis, which holds the codes, is not in use.
var ErrEmailCodesUnavailable = errors.New("email verification storage is unavailable")

// consumeEmailCodeScript compares one hash field (ARGV[1]) with ARGV[2] in one step, so parallel
// guesses cannot get around the attempt limit. A match deletes the entry, which ends both the code
// and the link. So does the ARGV[3]th wrong guess; 0 means wrong guesses are not counted.
// It returns the email address, or an empty string when there is no match.
const consumeEmailCodeScript = `
local hash = redis.call("HGET", KEYS[1], ARGV[1])
if not hash then
	return ""
end
if hash == ARGV[2] then
	local email = redis.call("HGET", KEYS[1], "email")
	redis.call("DEL", KEYS[1])
	return email
end
local limit = tonumber(ARGV[3])
if limit > 0 and redis.call("HINCRBY", KEYS[1], "attempts", 1) >= limit then
	redis.call("DEL", KEYS[1])
end
return ""
`

const (
	emailCodeField = "code"
	emailLinkField = "link"
)

// EmailCodeRepository keeps each user's pending email address in Redis, with the hashes of the
// code and link that verify it.
type EmailCodeRepository struct {
	cache *database.Cache
}

func NewEmailCodeRepository(cache *database.Cache) *EmailCodeRepository {
	return &EmailCodeRepository{cache: cache}
}

func emailCodeKey(userID uuid.UUID) string {
	return fmt.Sprintf("email:verify:%s", userID)
}

func (r *EmailCodeRepository) available() bool {
	return r.cache != nil && r.cache.Client != nil
}

// Save stores a pending address with its code and link hashes, replacing the user's previous one.
func (r *EmailCodeRepository) Save(ctx context.Context, userID uuid.UUID, email, codeHash, linkHash string, ttl time.Duration) error {
	if !r.available() {
		return ErrEmailCodesUnavailable
	}
	key := emailCodeKey(userID)
	_, err := r.cache.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, key)
		p.HSet(ctx, key, "email", email, emailCodeField, codeHash, emailLinkField, linkHash)
		p.Expire(ctx, key, ttl)
		return nil
	})
	return err
}

// ConsumeCode returns the pending address if codeHash matches, and removes it. It returns "" when
// the code is wrong, expired, or was guessed wrong maxAttempts times.
func (r *EmailCodeRepository) ConsumeCode(ctx context.Context, userID uuid.UUID, codeHash string, maxAttempts int) (string, error) {
	return r.consume(ctx, userID, emailCodeField, codeHash, maxAttempts)
}

// ConsumeLink does the same for the link. Its key is too long to guess, so wrong ones are not
// counted: they come from people who are not signed in, who could otherwise end a user's code.
func (r *EmailCodeRepository) ConsumeLink(ctx context.Context, userID uuid.UUID, linkHash string) (string, error) {
	return r.consume(ctx, userID, emailLinkField, linkHash, 0)
}

func (r *EmailCodeRepository) consume(ctx context.Context, userID uuid.UUID, field, hash string, maxAttempts int) (string, error) {
	if !r.available() {
		return "", ErrEmailCodesUnavailable
	}
	return r.cache.Client.Eval(ctx, consumeEmailCodeScript, []string{emailCodeKey(userID)}, field, hash, maxAttempts).Text()
}

// Delete drops the user's pending address, if any.
func (r *EmailCodeRepository) Delete(ctx context.Context, userID uuid.UUID) error {
	return r.cache.Delete(ctx, emailCodeKey(userID))
}
