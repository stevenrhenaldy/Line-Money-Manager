package money

import (
	"fmt"
	"math"
	"strings"
)

// Cents represents an integer monetary amount in minor units (1/100th).
type Cents int64

// FromFloat converts a floating-point currency amount to Cents using half-away-from-zero rounding.
func FromFloat(v float64) Cents {
	return Cents(math.Round(v * 100))
}

// Float64 converts Cents back to a floating-point currency amount.
func (c Cents) Float64() float64 {
	return float64(c) / 100.0
}

// Round2 rounds a float64 to 2 decimal places.
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// Format formats a monetary amount with the specified decimal places and comma thousand separators.
func Format(amount float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}

	raw := fmt.Sprintf("%.*f", decimals, amount)
	if strings.HasPrefix(raw, "-") && isAllZeroDigits(raw[1:]) {
		raw = raw[1:]
	}

	negative := strings.HasPrefix(raw, "-")
	if negative {
		raw = raw[1:]
	}

	intPart := raw
	fracPart := ""
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		intPart = raw[:dot]
		fracPart = raw[dot:]
	}

	grouped := addCommas(intPart)
	if negative {
		return "-" + grouped + fracPart
	}
	return grouped + fracPart
}

func isAllZeroDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			continue
		}
		if s[i] != '0' {
			return false
		}
	}
	return len(s) > 0
}

func addCommas(digits string) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}

	var b strings.Builder
	b.Grow(n + (n-1)/3)
	rem := n % 3
	if rem > 0 {
		b.WriteString(digits[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}
