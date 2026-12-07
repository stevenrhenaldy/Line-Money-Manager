package textutil

import (
	"errors"
	"regexp"
	"strings"
)

var (
	// ErrInvalidCarrierCode is returned when a Taiwan mobile carrier barcode does not match /XXXXXXX.
	ErrInvalidCarrierCode = errors.New("invalid carrier code; expected / followed by 7 characters (A-Z, 0-9, ., +, -)")

	carrierCodePattern = regexp.MustCompile(`^/[0-9A-Z.+\-]{7}$`)
)

// NormalizeCarrierCode trims, uppercases, and validates a Taiwan e-Invoice mobile carrier barcode.
// An empty string clears the carrier code and returns "", nil.
func NormalizeCarrierCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "", nil
	}
	if !carrierCodePattern.MatchString(code) {
		return "", ErrInvalidCarrierCode
	}
	return code, nil
}
