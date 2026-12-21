package textutil

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var likeEscaper = strings.NewReplacer(
	`\`, `\\`,
	`%`, `\%`,
	`_`, `\_`,
)

// Capitalize trims surrounding whitespace and uppercases the first UTF-8 rune.
func Capitalize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// TruncateRunes truncates s to at most maxRunes UTF-8 runes, optionally appending "...".
func TruncateRunes(s string, maxRunes int, ellipsis bool) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if ellipsis && maxRunes > 3 {
		return string(runes[:maxRunes-3]) + "..."
	}
	return string(runes[:maxRunes])
}

// SanitizeHeaderValue strips CR, LF, and other control characters, trims spaces, and truncates to maxRunes.
func SanitizeHeaderValue(s string, maxRunes int) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if maxRunes > 0 {
		return TruncateRunes(cleaned, maxRunes, false)
	}
	return cleaned
}

// MaskEmail hides most of an email address for logs, keeping the first character of the
// local part and the whole domain, e.g. "alice@example.com" becomes "a***@example.com".
// It returns "***" when s does not look like one address with a local part and a domain.
func MaskEmail(s string) string {
	if strings.ContainsAny(s, " \t\r\n") || strings.Count(s, "@") != 1 {
		return "***"
	}
	at := strings.IndexByte(s, '@')
	local, domain := s[:at], s[at+1:]
	if local == "" || domain == "" || !strings.Contains(domain, ".") {
		return "***"
	}
	first, _ := utf8.DecodeRuneInString(local)
	return string(first) + "***@" + domain
}

// EscapeLike escapes SQL LIKE/ILIKE wildcards (\, %, _) using backslash.
func EscapeLike(s string) string {
	return likeEscaper.Replace(s)
}
