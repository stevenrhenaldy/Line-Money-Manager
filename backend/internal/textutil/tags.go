package textutil

import (
	"encoding/json"
	"strings"
	"unicode"
)

const (
	MaxTagRunes        = 32
	MaxTagsPerTx       = 10
)

// NormalizeTag cleans a single tag into a lowercase, `#`-free identifier (<= 32 runes).
// Returns "" if the input contains no valid tag characters.
func NormalizeTag(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimLeft(s, "#＃")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s))
	lastDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || unicode.IsSpace(r):
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}

	out := strings.Trim(b.String(), "-_")
	if out == "" {
		return ""
	}
	return TruncateRunes(out, MaxTagRunes, false)
}

// NormalizeTags deduplicates and normalizes a slice of raw tags (capped at MaxTagsPerTx).
func NormalizeTags(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, min(len(raw), MaxTagsPerTx))
	for _, item := range raw {
		norm := NormalizeTag(item)
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
		if len(out) >= MaxTagsPerTx {
			break
		}
	}
	return out
}

// ExtractHashtags extracts normalized `#tag` tokens from free-form text (supports Latin and CJK).
func ExtractHashtags(note string) []string {
	if note == "" {
		return []string{}
	}
	var raw []string
	runes := []rune(note)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '#' && runes[i] != '＃' {
			continue
		}
		// Require start of string or non-tag rune before '#' so URLs/hex fragments mid-word aren't split.
		if i > 0 && isTagRune(runes[i-1]) {
			continue
		}
		j := i + 1
		for j < len(runes) && isTagRune(runes[j]) {
			j++
		}
		if j > i+1 {
			raw = append(raw, string(runes[i+1:j]))
		}
		i = j - 1
	}
	return NormalizeTags(raw)
}

// MergeTags combines explicit tag inputs with any `#tags` found in note, deduplicated and normalized.
func MergeTags(explicit []string, note string) []string {
	combined := make([]string, 0, len(explicit)+4)
	combined = append(combined, explicit...)
	combined = append(combined, ExtractHashtags(note)...)
	return NormalizeTags(combined)
}

// EncodeTagsJSON serializes normalized tags into JSON array bytes ("[]" when empty).
func EncodeTagsJSON(tags []string) []byte {
	norm := NormalizeTags(tags)
	raw, err := json.Marshal(norm)
	if err != nil {
		return []byte("[]")
	}
	return raw
}

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_'
}
