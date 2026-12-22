package match

import "testing"

func TestHintListsAreWellFormed(t *testing.T) {
	known := map[string]bool{
		"": true, "food": true, "transport": true, "shopping": true, "bills": true, "entertainment": true, "health": true,
	}
	for list, hints := range map[string][]categoryHint{"company": companyHints, "item": itemHints} {
		seen := map[string]bool{}
		for _, hint := range hints {
			if !known[hint.category] {
				t.Errorf("%s: unknown category %q", list, hint.category)
			}
			for _, word := range hint.words {
				if got := hintedCategory(word, hints); got != hint.category {
					t.Errorf("%s: %q gives %q, want %q: an earlier word matches, or it is not lowercase with 台", list, word, got, hint.category)
				}
				if seen[word] {
					t.Errorf("%s: %q is listed twice", list, word)
				}
				seen[word] = true
			}
		}
	}
}
