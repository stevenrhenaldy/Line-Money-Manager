package textutil

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	taxPattern    = regexp.MustCompile(`^[0-9]{8}$`)
	spaceRunRegex = regexp.MustCompile(`\s+`)
	digitsOnlyRe  = regexp.MustCompile(`^[0-9]+$`)
)

// NormalizeMerchantKey normalizes a merchant name or "tax:<8-digit>" pattern into a canonical
// lookup key and a clean display pattern. Returns ("", "") when the input is invalid.
func NormalizeMerchantKey(raw string) (key string, display string) {
	collapsed := strings.TrimSpace(spaceRunRegex.ReplaceAllString(raw, " "))
	if collapsed == "" {
		return "", ""
	}

	if len(collapsed) >= 4 && strings.EqualFold(collapsed[:4], "tax:") {
		digits := strings.TrimSpace(collapsed[4:])
		if !taxPattern.MatchString(digits) {
			return "", ""
		}
		canonical := "tax:" + digits
		return canonical, canonical
	}

	truncated := TruncateRunes(collapsed, 128, false)
	if utf8.RuneCountInString(truncated) < 2 {
		return "", ""
	}
	return strings.ToLower(truncated), truncated
}

// ExtractMerchantFromNote extracts the merchant/store prefix from a transaction note,
// stripping #tags and trailing " - item details". Returns "" if no valid merchant is found.
func ExtractMerchantFromNote(note string) string {
	cleaned := StripTagTokens(note)
	if cleaned == "" {
		return ""
	}

	if idx := strings.Index(cleaned, " - "); idx >= 0 {
		cleaned = strings.TrimSpace(cleaned[:idx])
	}

	runeCount := utf8.RuneCountInString(cleaned)
	if runeCount < 2 || runeCount > 64 {
		return ""
	}
	if digitsOnlyRe.MatchString(cleaned) {
		return ""
	}
	low := strings.ToLower(cleaned)
	if low == "receipt" || strings.HasPrefix(low, "invoice ") {
		return ""
	}
	return cleaned
}

// CompanySuffix ends the legal name of a Taiwanese company. A branch name may follow it.
const CompanySuffix = "有限公司"

// CompanyName drops the branch from a Taiwanese company name, so that every branch counts as the
// same store: "統一超商股份有限公司新竹市第一五七分公司" -> "統一超商股份有限公司". Other names are unchanged.
func CompanyName(name string) string {
	if i := strings.Index(name, CompanySuffix); i > 0 {
		return name[:i+len(CompanySuffix)]
	}
	return name
}

// StripTagTokens removes #tag tokens from text and normalizes whitespace.
func StripTagTokens(text string) string {
	fields := strings.Fields(text)
	kept := make([]string, 0, len(fields))
	for _, f := range fields {
		if strings.HasPrefix(f, "#") && len(f) > 1 {
			continue
		}
		kept = append(kept, f)
	}
	return strings.TrimSpace(strings.Join(kept, " "))
}
