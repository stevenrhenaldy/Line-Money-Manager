package match

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// categoryHint maps words to a built-in expense category.
type categoryHint struct {
	category string
	words    []string
}

// hintedCategory returns the category of the first hint with a word in text, or "". Hints are
// checked from top to bottom. Their words use 台, not 臺, and lowercase Latin letters.
func hintedCategory(text string, hints []categoryHint) string {
	text = strings.ReplaceAll(strings.ToLower(text), "臺", "台")
	for _, hint := range hints {
		for _, word := range hint.words {
			if containsWord(text, word) {
				return hint.category
			}
		}
	}
	return ""
}

// containsWord finds Chinese words anywhere, but Latin words only on their own or as a plural,
// so that "tea" is not found in "steam".
func containsWord(text, word string) bool {
	if hasNonASCII(word) {
		return strings.Contains(text, word)
	}
	for rest := text; ; {
		before, after, found := strings.Cut(rest, word)
		if !found {
			return false
		}
		prev, _ := utf8.DecodeLastRuneInString(text[:len(text)-len(rest)+len(before)])
		if !isLatinLetter(prev) && (!startsWithLatinLetter(after) || !startsWithLatinLetter(strings.TrimPrefix(after, "s"))) {
			return true
		}
		rest = after
	}
}

func startsWithLatinLetter(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return isLatinLetter(r)
}

func isLatinLetter(r rune) bool {
	return unicode.Is(unicode.Latin, r)
}
