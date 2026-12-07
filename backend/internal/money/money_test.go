package money

import "testing"

func TestCentsExactArithmetic(t *testing.T) {
	if got := FromFloat(0.1) + FromFloat(0.2); got != FromFloat(0.3) {
		t.Fatalf("FromFloat(0.1) + FromFloat(0.2) = %d, want %d", got, FromFloat(0.3))
	}
	if got := FromFloat(0.3).Float64(); got != 0.3 {
		t.Fatalf("Float64() = %v, want 0.3", got)
	}
	if got := FromFloat(-12.345); got != -1235 {
		t.Fatalf("FromFloat(-12.345) = %d, want -1235", got)
	}
}

func TestRound2(t *testing.T) {
	cases := []struct {
		in   float64
		want float64
	}{
		{0.1 + 0.2, 0.3},
		{1.235, 1.24},
		{12.344, 12.34},
		{-12.345, -12.35},
		{0, 0},
	}
	for _, tc := range cases {
		if got := Round2(tc.in); got != tc.want {
			t.Errorf("Round2(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		amount   float64
		decimals int
		want     string
	}{
		{0, 2, "0.00"},
		{-0.0001, 2, "0.00"},
		{-0.0, 0, "0"},
		{123, 0, "123"},
		{1234, 0, "1,234"},
		{1234567.89, 2, "1,234,567.89"},
		{-1234.5, 2, "-1,234.50"},
		{1234.56, -2, "1,235"},
		{99.9, 1, "99.9"},
	}
	for _, tc := range cases {
		if got := Format(tc.amount, tc.decimals); got != tc.want {
			t.Errorf("Format(%v, %d) = %q, want %q", tc.amount, tc.decimals, got, tc.want)
		}
	}
}
