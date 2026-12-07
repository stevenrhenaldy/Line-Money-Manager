package textutil

import (
	"strings"
	"unicode"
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

// EscapeLike escapes SQL LIKE/ILIKE wildcards (\, %, _) using backslash.
func EscapeLike(s string) string {
	return likeEscaper.Replace(s)
}
