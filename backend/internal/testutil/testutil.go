// Package testutil holds helpers shared by the test suites.
package testutil

import "github.com/google/uuid"

// UUID returns the deterministic UUID for fixture number n. The same n always gives the
// same id, so fixtures keep the relationships they had when ids were integers.
func UUID(n int) uuid.UUID {
	var b [16]byte
	v := uint64(n)
	for i := 15; i >= 8; i-- {
		b[i] = byte(v)
		v >>= 8
	}
	return uuid.UUID(b)
}
