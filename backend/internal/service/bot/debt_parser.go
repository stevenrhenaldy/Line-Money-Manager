package bot

import (
	"strings"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

type DebtQuickEntry struct {
	Direction    string
	Counterparty string
	Amount       float64
	Note         string
}

type DebtSettleCommand struct {
	Counterparty string
	Amount       *float64
}

func isDebtListCommand(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "!debts", "!debt", "!iou", "/debts", "/iou", "借還", "欠款":
		return true
	default:
		return false
	}
}

// lentPhrases start a message where I lend money to someone.
// Indonesian covers the spoken forms: the -in, -i and -kan endings and
// "kasih pinjam" style phrases (see debtGivePhrases).
var lentPhrases = []string{
	"lent", "lend", "借出", "借給",
	"pinjamkan", "pinjemkan", "meminjamkan",
	"pinjamin", "pinjemin", "minjamin", "minjemin",
	"pinjami", "pinjemi", "minjami", "minjemi",
	"piutang",
	"utangin", "hutangin", "ngutangin",
	"utangi", "hutangi", "ngutangi",
}

// borrowedPhrases start a message where I borrow money from someone,
// including the di- forms ("dipinjemin": someone lent it to me).
var borrowedPhrases = []string{
	"borrowed", "borrow", "借入", "欠",
	"pinjam", "pinjem", "minjam", "minjem", "meminjam",
	"utang", "hutang", "ngutang", "ngehutang", "berutang", "berhutang",
	"kasbon",
	"dipinjamin", "dipinjemin", "dipinjami", "dipinjemi",
	"dipinjamkan", "dipinjemkan",
	"diutangin", "dihutangin", "diutangi", "dihutangi",
}

// debtGivePhrases are "give a loan" phrases: kasih pinjam is lending,
// dikasih pinjam (was given a loan) is borrowing.
var (
	debtGiveVerbs   = []string{"kasih", "kasi", "ngasih", "ngasi"}
	debtGivenVerbs  = []string{"dikasih", "dikasi"}
	debtLoanObjects = []string{"pinjam", "pinjem", "pinjaman", "utang", "hutang"}
)

// debtLinkWords may sit between the verb and the person, as in
// "pinjem ke joel 100", "utang sama joel 100" or "lent to Alex 500".
var debtLinkWords = map[string]bool{
	"ke": true, "dari": true, "sama": true, "ama": true, "to": true, "from": true,
}

// debtDirectionPhrases maps every one- or two-word opening phrase to its direction.
var debtDirectionPhrases = buildDebtDirectionPhrases()

func buildDebtDirectionPhrases() map[string]string {
	phrases := make(map[string]string)
	for _, p := range lentPhrases {
		phrases[p] = model.DebtDirectionLent
	}
	for _, p := range borrowedPhrases {
		phrases[p] = model.DebtDirectionBorrowed
	}
	for _, obj := range debtLoanObjects {
		for _, verb := range debtGiveVerbs {
			phrases[verb+" "+obj] = model.DebtDirectionLent
		}
		for _, verb := range debtGivenVerbs {
			phrases[verb+" "+obj] = model.DebtDirectionBorrowed
		}
	}
	return phrases
}

// parseDebtDirection reads the lending or borrowing phrase at the start of fields and
// returns its direction and how many words it used. Two-word phrases win.
func parseDebtDirection(fields []string) (dir string, words int, ok bool) {
	if len(fields) >= 2 {
		phrase := strings.ToLower(fields[0] + " " + fields[1])
		if dir, ok := debtDirectionPhrases[phrase]; ok {
			return dir, 2, true
		}
	}
	if len(fields) >= 1 {
		if dir, ok := debtDirectionPhrases[strings.ToLower(fields[0])]; ok {
			return dir, 1, true
		}
	}
	return "", 0, false
}

// skipDebtLinkWord drops a leading link word ("ke", "dari", "sama", ...) when a
// person still follows it.
func skipDebtLinkWord(tokens []string) []string {
	if len(tokens) >= 2 && debtLinkWords[strings.ToLower(tokens[0])] {
		return tokens[1:]
	}
	return tokens
}

// ParseDebtQuickEntry parses single-line lending/borrowing messages such as:
//   - "lent Alex 500 dinner" / "lent 500 Alex dinner"
//   - "borrowed Bob 300 taxi"
//   - "借出 Alex 500 晚餐" / "借入 Bob 300 計程車"
//   - "pinjamkan Alex 500 makan" / "pinjam Bob 300 taksi"
//   - "pinjemin Alex 500" / "kasih pinjam Alex 500" / "kasbon 300 Bob"
//   - "utang ke Alex 500" / "pinjem 500 dari Alex"
func ParseDebtQuickEntry(text string) (*DebtQuickEntry, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}

	fields := strings.Fields(trimmed)
	dir, words, ok := parseDebtDirection(fields)
	if !ok {
		return nil, false
	}

	rest := skipDebtLinkWord(fields[words:])
	if len(rest) < 2 {
		return nil, false
	}
	// Format A: <verb> <person> <amount> [note...]
	if amt, _, _, ok := parseAmountToken(rest[1]); ok && amt > 0 {
		person := strings.TrimSpace(rest[0])
		if person == "" {
			return nil, false
		}
		note := strings.TrimSpace(strings.Join(rest[2:], " "))
		return &DebtQuickEntry{
			Direction:    dir,
			Counterparty: person,
			Amount:       amt,
			Note:         note,
		}, true
	}

	// Format B: <verb> <amount> <person> [note...]
	if amt, _, _, ok := parseAmountToken(rest[0]); ok && amt > 0 && len(rest) >= 2 {
		afterAmount := skipDebtLinkWord(rest[1:])
		person := strings.TrimSpace(afterAmount[0])
		if person == "" {
			return nil, false
		}
		note := strings.TrimSpace(strings.Join(afterAmount[1:], " "))
		return &DebtQuickEntry{
			Direction:    dir,
			Counterparty: person,
			Amount:       amt,
			Note:         note,
		}, true
	}

	return nil, false
}

// ParseDebtSettleCommand parses quick repayment/settlement messages:
//   - "settled Alex" / "還清 Alex" / "lunas Alex"
//   - "paid Alex 200" / "收款 Alex 200" / "還款 Alex 200" / "bayar Alex 200"
func ParseDebtSettleCommand(text string) (*DebtSettleCommand, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}

	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return nil, false
	}

	verb := strings.ToLower(fields[0])
	var isFullOnly, isPaid bool
	switch verb {
	case "settled", "settle", "還清", "結清", "lunas":
		isFullOnly = true
	case "paid", "repaid", "收款", "還款", "bayar":
		isPaid = true
	default:
		return nil, false
	}

	if isFullOnly {
		person := strings.TrimSpace(strings.Join(fields[1:], " "))
		if person == "" {
			return nil, false
		}
		return &DebtSettleCommand{Counterparty: person}, true
	}

	if isPaid {
		// Check if last token is an amount: "paid Alex 200"
		if len(fields) >= 3 {
			if amt, _, _, ok := parseAmountToken(fields[len(fields)-1]); ok && amt > 0 {
				person := strings.TrimSpace(strings.Join(fields[1:len(fields)-1], " "))
				if person != "" {
					return &DebtSettleCommand{Counterparty: person, Amount: &amt}, true
				}
			}
		}
		// "paid Alex" -> full settle
		person := strings.TrimSpace(strings.Join(fields[1:], " "))
		if person == "" {
			return nil, false
		}
		return &DebtSettleCommand{Counterparty: person}, true
	}

	return nil, false
}
