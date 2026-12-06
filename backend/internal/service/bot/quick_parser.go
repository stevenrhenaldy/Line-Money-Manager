package bot

import (
	"math"
	"strconv"
	"strings"
)

// QuickEntry represents a parsed free-text transaction message like "lunch 150 ramen".
type QuickEntry struct {
	CandidateKeywords []string // Ordered from longest phrase to shortest
	Amount            float64
	Note              string
}

// ParseQuickEntry extracts the last positive amount, leading candidate category phrases,
// and the note (trailing words if present, otherwise leading words).
func ParseQuickEntry(text string) (*QuickEntry, bool) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) < 2 {
		return nil, false
	}

	numIdx := -1
	var amount float64
	for i, tok := range fields {
		cleaned := strings.ReplaceAll(tok, ",", "")
		if v, err := strconv.ParseFloat(cleaned, 64); err == nil && v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
			numIdx = i
			amount = math.Round(v*100) / 100
		}
	}

	if numIdx <= 0 || amount <= 0 {
		return nil, false
	}

	startWords := fields[:numIdx]
	endWords := fields[numIdx+1:]

	candidates := make([]string, 0, len(startWords))
	for end := len(startWords); end >= 1; end-- {
		candidates = append(candidates, strings.ToLower(strings.Join(startWords[:end], " ")))
	}

	note := strings.Join(endWords, " ")
	if note == "" {
		note = strings.Join(startWords, " ")
	}

	return &QuickEntry{
		CandidateKeywords: candidates,
		Amount:            amount,
		Note:              note,
	}, true
}
