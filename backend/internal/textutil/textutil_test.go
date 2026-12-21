package textutil

import (
	"testing"
	"unicode/utf8"
)

func TestCapitalize(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"food", "Food"},
		{"  custom  ", "Custom"},
		{"早餐", "早餐"},
		{"🍜ramen", "🍜ramen"},
		{"über", "Über"},
	}
	for _, tc := range cases {
		got := Capitalize(tc.in)
		if got != tc.want {
			t.Errorf("Capitalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("Capitalize(%q) produced invalid UTF-8: %q", tc.in, got)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := TruncateRunes("你好世界歡迎", 4, false); got != "你好世界" || !utf8.ValidString(got) {
		t.Errorf("TruncateRunes CJK = %q", got)
	}
	if got := TruncateRunes("🍜🍕🍔🍟", 2, false); got != "🍜🍕" || !utf8.ValidString(got) {
		t.Errorf("TruncateRunes emoji = %q", got)
	}
	if got := TruncateRunes("abcdefgh", 6, true); got != "abc..." {
		t.Errorf("TruncateRunes ellipsis = %q, want abc...", got)
	}
	if got := TruncateRunes("abc", 5, true); got != "abc" {
		t.Errorf("TruncateRunes short = %q, want abc", got)
	}
	if got := TruncateRunes("abc", 0, false); got != "" {
		t.Errorf("TruncateRunes zero = %q, want empty", got)
	}
}

func TestSanitizeHeaderValue(t *testing.T) {
	got := SanitizeHeaderValue("  report\r\nX-Injected: evil\x00  ", 100)
	want := "reportX-Injected: evil"
	if got != want {
		t.Errorf("SanitizeHeaderValue = %q, want %q", got, want)
	}

	got = SanitizeHeaderValue("  早餐清單\n\r ", 2)
	if got != "早餐" || !utf8.ValidString(got) {
		t.Errorf("SanitizeHeaderValue CJK truncate = %q", got)
	}
}

func TestEscapeLike(t *testing.T) {
	got := EscapeLike(`100%_off\deal`)
	want := `100\%\_off\\deal`
	if got != want {
		t.Errorf("EscapeLike = %q, want %q", got, want)
	}
}

func TestMaskEmail(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"ascii", "alice@example.com", "a***@example.com"},
		{"single char local", "a@example.com", "a***@example.com"},
		{"subdomain", "bob.smith@mail.example.co.uk", "b***@mail.example.co.uk"},
		{"multibyte local", "早安@example.com", "早***@example.com"},
		{"empty", "", "***"},
		{"no at sign", "alice.example.com", "***"},
		{"empty local", "@example.com", "***"},
		{"empty domain", "alice@", "***"},
		{"domain without dot", "alice@localhost", "***"},
		{"two at signs", "alice@evil@example.com", "***"},
		{"whitespace", "alice @example.com", "***"},
		{"newline injection", "alice@example.com\r\nBcc: x@y.z", "***"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaskEmail(tc.in); got != tc.want {
				t.Errorf("MaskEmail(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
