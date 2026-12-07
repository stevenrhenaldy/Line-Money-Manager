package textutil

import (
	"errors"
	"testing"
)

func TestNormalizeCarrierCode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty", input: "", want: ""},
		{name: "whitespace only", input: "   ", want: ""},
		{name: "lowercase and padded", input: " /ab12+-. ", want: "/AB12+-."},
		{name: "already valid", input: "/123ABCD", want: "/123ABCD"},
		{name: "missing leading slash", input: "AB123456", wantErr: true},
		{name: "too short", input: "/123456", wantErr: true},
		{name: "too long", input: "/12345678", wantErr: true},
		{name: "invalid dollar char", input: "/ABC$DEF", wantErr: true},
		{name: "invalid underscore char", input: "/ABC_DEF", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeCarrierCode(tc.input)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidCarrierCode) {
					t.Fatalf("NormalizeCarrierCode(%q) error = %v, want ErrInvalidCarrierCode", tc.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeCarrierCode(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeCarrierCode(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
