package idgen

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewIsVersion7(t *testing.T) {
	id := New()
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		t.Fatalf("New() = %s, want UUIDv7 RFC 4122 variant", id)
	}
}

func TestNewAtEncodesTimestamp(t *testing.T) {
	at := time.Date(2024, 3, 15, 10, 20, 30, 123_456_789, time.UTC)
	id := NewAt(at)
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		t.Fatalf("NewAt() = %s, want UUIDv7", id)
	}
	ms := uint64(0)
	for _, b := range id[:6] {
		ms = ms<<8 | uint64(b)
	}
	if int64(ms) != at.UnixMilli() {
		t.Fatalf("timestamp bits = %d, want %d", ms, at.UnixMilli())
	}
}

func TestNewAtSortsByCreationTime(t *testing.T) {
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	older := NewAt(base)
	sameMsEarlier := NewAt(base.Add(100 * time.Microsecond))
	sameMsLater := NewAt(base.Add(900 * time.Microsecond))
	newer := NewAt(base.Add(time.Second))

	ordered := []struct {
		name string
		a, b []byte
	}{
		{"older < sameMsEarlier", older[:], sameMsEarlier[:]},
		{"sameMsEarlier < sameMsLater", sameMsEarlier[:], sameMsLater[:]},
		{"sameMsLater < newer", sameMsLater[:], newer[:]},
	}
	for _, o := range ordered {
		if bytes.Compare(o.a, o.b) >= 0 {
			t.Errorf("%s: ids not ordered", o.name)
		}
	}
}
