package bot

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

// QuickEntry represents a parsed natural-language transaction message like
// "lunch 12.50", "+salary 4500", "12.50 lunch", "NT$150 牛肉麵", or "午餐150".
type QuickEntry struct {
	ExplicitType      *model.TransactionType
	HasCurrencySymbol bool
	CandidateKeywords []string // Ordered deduplicated phrases and tokens, longest/leading first
	Amount            float64
	Note              string
}

var currencyPrefixes = []string{"nt$", "hk$", "s$", "rm", "rp", "$", "€", "£", "¥", "₩", "฿"}
var currencySuffixes = []string{"元", "塊", "usd", "twd", "idr", "jpy", "eur", "sgd", "hkd", "myr"}

// ParseQuickEntry extracts a positive monetary amount, optional +/- type hint,
// candidate category keywords, and a clean note from a single-line chat message.
func ParseQuickEntry(text string) (*QuickEntry, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}

	fields := strings.Fields(trimmed)
	var explicitType *model.TransactionType
	hasCurrency := false

	// Check explicit +/- on the very first token (e.g. "+salary 4500" or "-coffee 4.50").
	if len(fields) > 0 {
		if strings.HasPrefix(fields[0], "+") && len(fields[0]) > 1 {
			t := model.TypeIncome
			explicitType = &t
		} else if strings.HasPrefix(fields[0], "-") && len(fields[0]) > 1 {
			t := model.TypeExpense
			explicitType = &t
		}
	}

	// Single glued token support: e.g. "午餐150", "+薪水45000", "lunch12.50", "咖啡$85".
	if len(fields) == 1 {
		if splitFields, ok := splitCompactToken(fields[0]); ok {
			fields = splitFields
		} else {
			return nil, false
		}
	}

	numIdx := -1
	var amount float64
	for i, tok := range fields {
		parsedAmt, tokType, tokCurr, ok := parseAmountToken(tok)
		if ok {
			numIdx = i
			amount = parsedAmt
			if tokType != nil {
				explicitType = tokType
			}
			if tokCurr {
				hasCurrency = true
			}
		}
	}

	if numIdx < 0 || amount <= 0 {
		return nil, false
	}

	startWords := cleanWords(fields[:numIdx])
	endWords := cleanWords(fields[numIdx+1:])
	if len(startWords) == 0 && len(endWords) == 0 {
		return nil, false
	}

	candidates := buildCandidates(startWords, endWords)
	if len(candidates) == 0 {
		return nil, false
	}

	note := buildNote(startWords, endWords)

	return &QuickEntry{
		ExplicitType:      explicitType,
		HasCurrencySymbol: hasCurrency,
		CandidateKeywords: candidates,
		Amount:            amount,
		Note:              note,
	}, true
}

// splitCompactToken splits a single glued token like "午餐150" or "+薪水45000" into
// ["午餐", "150"] when it ends with a valid monetary number and has a non-empty text prefix.
func splitCompactToken(tok string) ([]string, bool) {
	runes := []rune(tok)
	// Walk backward across digits, '.', ',', and optional currency suffixes/prefixes.
	end := len(runes)
	if end < 2 {
		return nil, false
	}

	// Find where trailing numeric (and optional currency/sign) starts.
	split := end
	seenDigit := false
	for i := end - 1; i >= 0; i-- {
		r := runes[i]
		if unicode.IsDigit(r) {
			seenDigit = true
			split = i
			continue
		}
		if seenDigit && (r == '.' || r == ',') {
			split = i
			continue
		}
		break
	}
	if !seenDigit || split == 0 {
		return nil, false
	}

	// Include optional '+' / '-' / '$' directly before the number if preceded by non-empty text.
	if split > 1 && (runes[split-1] == '+' || runes[split-1] == '-' || runes[split-1] == '$') {
		split--
	}

	prefix := strings.TrimSpace(string(runes[:split]))
	numPart := strings.TrimSpace(string(runes[split:]))
	if prefix == "" || prefix == "+" || prefix == "-" {
		return nil, false
	}
	if _, _, _, ok := parseAmountToken(numPart); !ok {
		return nil, false
	}
	return []string{prefix, numPart}, true
}

func parseAmountToken(tok string) (amount float64, explicitType *model.TransactionType, hasCurrency bool, ok bool) {
	s := strings.TrimSpace(tok)
	if s == "" || strings.Contains(s, ":") {
		return 0, nil, false, false
	}

	// Leading sign
	if strings.HasPrefix(s, "+") {
		t := model.TypeIncome
		explicitType = &t
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "-") {
		t := model.TypeExpense
		explicitType = &t
		s = strings.TrimSpace(s[1:])
	}

	lower := strings.ToLower(s)
	for _, p := range currencyPrefixes {
		if strings.HasPrefix(lower, p) {
			hasCurrency = true
			s = s[len(p):]
			lower = strings.ToLower(s)
			break
		}
	}
	for _, suf := range currencySuffixes {
		if strings.HasSuffix(lower, suf) && len(s) > len(suf) {
			hasCurrency = true
			s = s[:len(s)-len(suf)]
			break
		}
	}

	s, ok = normalizeAmountSeparators(strings.TrimSpace(s))
	if !ok || s == "" {
		return 0, nil, false, false
	}

	// Reject leading-zero multi-digit integers like phone numbers "0912345678"
	if len(s) > 1 && s[0] == '0' && s[1] != '.' {
		return 0, nil, false, false
	}

	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v > 1e9 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, nil, false, false
	}

	return math.Round(v*100) / 100, explicitType, hasCurrency, true
}

func cleanWords(words []string) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		trimmed := strings.TrimSpace(w)
		trimmed = strings.TrimLeft(trimmed, "+-")
		trimmed = strings.TrimSpace(trimmed)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func buildCandidates(startWords, endWords []string) []string {
	seen := make(map[string]struct{})
	candidates := make([]string, 0, len(startWords)*2+len(endWords)*2)
	add := func(s string) {
		k := strings.ToLower(strings.TrimSpace(s))
		if k == "" {
			return
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			candidates = append(candidates, k)
		}
	}

	// 1. Leading phrases from longest to shortest (preserves category-first priority)
	for end := len(startWords); end >= 1; end-- {
		add(strings.Join(startWords[:end], " "))
	}
	// 2. Trailing phrases (for "<amount> <category/note>" patterns)
	for end := len(endWords); end >= 1; end-- {
		add(strings.Join(endWords[:end], " "))
	}
	// 3. Individual tokens from both sides
	for _, w := range startWords {
		add(w)
	}
	for _, w := range endWords {
		add(w)
	}

	return candidates
}

func buildNote(startWords, endWords []string) string {
	switch {
	case len(startWords) > 0 && len(endWords) > 0:
		if len(startWords) == 1 {
			return strings.Join(endWords, " ")
		}
		return strings.Join(append(append([]string{}, startWords...), endWords...), " ")
	case len(endWords) > 0:
		return strings.Join(endWords, " ")
	default:
		return strings.Join(startWords, " ")
	}
}

// normalizeAmountSeparators turns an amount written with "." or "," separators into
// plain "1234.5" form. It decides by the number's shape, so Indonesian (50.000,
// 10.000,50) and Taiwan/US (50,000, 10,000.50) styles both work:
//   - both separators: the last one is the decimal point ("10.000,50" -> 10000.50)
//   - one separator used twice or more: thousands ("1.500.000" -> 1500000)
//   - one separator followed by exactly 3 digits: thousands ("50.000" -> 50000),
//     unless the whole part is 0 ("0.500" -> 0.5)
//   - one separator followed by 1, 2 or 4+ digits: decimal ("12,50" -> 12.50)
//
// Thousands groups must be exactly 3 digits, so "1.5.0" is not an amount.
func normalizeAmountSeparators(s string) (string, bool) {
	lastDot := strings.LastIndex(s, ".")
	lastComma := strings.LastIndex(s, ",")

	switch {
	case lastDot < 0 && lastComma < 0:
		return s, true

	case lastDot >= 0 && lastComma >= 0:
		decimalSep, thousandsSep := ".", ","
		if lastComma > lastDot {
			decimalSep, thousandsSep = ",", "."
		}
		cut := strings.LastIndex(s, decimalSep)
		whole, frac := s[:cut], s[cut+1:]
		if strings.Contains(frac, thousandsSep) || strings.Contains(whole, decimalSep) {
			return "", false
		}
		whole, ok := joinThousands(whole, thousandsSep)
		if !ok {
			return "", false
		}
		return whole + "." + frac, true
	}

	sep := "."
	if lastComma >= 0 {
		sep = ","
	}
	if strings.Count(s, sep) >= 2 {
		return joinThousands(s, sep)
	}
	cut := strings.Index(s, sep)
	whole, frac := s[:cut], s[cut+1:]
	if len(frac) == 3 && whole != "0" && whole != "" {
		return whole + frac, true
	}
	return whole + "." + frac, true
}

// joinThousands removes thousands separators after checking each group after the
// first has exactly 3 digits.
func joinThousands(s, sep string) (string, bool) {
	groups := strings.Split(s, sep)
	if groups[0] == "" {
		return "", false
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return "", false
		}
	}
	return strings.Join(groups, ""), true
}
