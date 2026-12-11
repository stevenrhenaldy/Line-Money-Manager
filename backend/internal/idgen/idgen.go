// Package idgen creates the UUIDv7 primary keys used by every table.
package idgen

import (
	"crypto/rand"
	"time"

	"github.com/google/uuid"
)

// New returns a new time-ordered UUIDv7 for a row created now.
func New() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

// NewAt returns a UUIDv7 whose 48-bit timestamp is t (millisecond precision), so
// rows imported from an older database keep their creation order when sorted by id.
// The 12 bits after the version nibble hold the sub-millisecond fraction, which keeps
// rows created within the same millisecond in order too (RFC 9562, method 3). The
// rest is random.
func NewAt(t time.Time) uuid.UUID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return New()
	}
	ms := uint64(t.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	frac := uint64(t.Nanosecond()%1_000_000) * 4096 / 1_000_000
	b[6] = 0x70 | byte(frac>>8)&0x0f
	b[7] = byte(frac)
	b[8] = (b[8] & 0x3f) | 0x80
	return uuid.UUID(b)
}
