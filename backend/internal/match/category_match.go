package match

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

// CategoryTargets returns deduplicated, lowercased, trimmed match targets (name and aliases) for a category.
func CategoryTargets(cat *model.Category) []string {
	if cat == nil {
		return nil
	}

	seen := make(map[string]struct{})
	targets := make([]string, 0, 4)
	add := func(s string) {
		norm := strings.TrimSpace(strings.ToLower(s))
		if norm == "" {
			return
		}
		if _, ok := seen[norm]; ok {
			return
		}
		seen[norm] = struct{}{}
		targets = append(targets, norm)
	}

	add(cat.Name)
	if len(cat.Aliases) > 0 {
		var aliases []string
		if err := json.Unmarshal(cat.Aliases, &aliases); err == nil {
			for _, a := range aliases {
				add(a)
			}
		}
	}
	return targets
}

// ScoreKeyword scores how well kw matches target (0 = no match, 100 = exact).
func ScoreKeyword(kw, target string, allowTypo bool) int {
	k := strings.TrimSpace(strings.ToLower(kw))
	t := strings.TrimSpace(strings.ToLower(target))
	if k == "" || t == "" {
		return 0
	}

	if k == t {
		return 100
	}
	if strings.HasPrefix(t, k) {
		return 80
	}

	minRunes := 3
	if hasNonASCII(k) {
		minRunes = 2
	}
	if utf8.RuneCountInString(k) >= minRunes && strings.Contains(t, k) {
		return 65
	}

	if !allowTypo {
		return 0
	}

	kr := []rune(k)
	tr := []rune(t)
	maxLen := len(kr)
	if len(tr) > maxLen {
		maxLen = len(tr)
	}
	if maxLen < 4 {
		return 0
	}

	dist := levenshteinRunes(kr, tr)
	if dist == 1 {
		return 55
	}
	if dist == 2 && maxLen >= 6 {
		return 40
	}
	return 0
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func levenshteinRunes(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := 0; j <= len(b); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}
