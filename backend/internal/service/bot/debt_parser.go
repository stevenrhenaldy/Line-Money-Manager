package bot

import (
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/model"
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

// debtDirectionPhrases maps the words that start a lending or borrowing message to
// its direction. Phrases may be one or two words; longer phrases are matched first.
// Indonesian covers the everyday spoken forms: pinjem/pinjam, -in/-kan for lending,
// di- for "was lent to me", and kasih pinjam / kasbon.
var debtDirectionPhrases = map[string]string{
	// Lent: I lend money to someone.
	"lent": model.DebtDirectionLent, "lend": model.DebtDirectionLent,
	"借出": model.DebtDirectionLent, "借給": model.DebtDirectionLent,
	"pinjamkan": model.DebtDirectionLent, "pinjemkan": model.DebtDirectionLent,
	"pinjamin": model.DebtDirectionLent, "pinjemin": model.DebtDirectionLent,
	"minjamin": model.DebtDirectionLent, "minjemin": model.DebtDirectionLent,
	"meminjamkan": model.DebtDirectionLent, "piutang": model.DebtDirectionLent,
	"utangin": model.DebtDirectionLent, "hutangin": model.DebtDirectionLent,
	"ngutangin":    model.DebtDirectionLent,
	"kasih pinjam": model.DebtDirectionLent, "kasih pinjem": model.DebtDirectionLent,
	"kasi pinjam": model.DebtDirectionLent, "kasi pinjem": model.DebtDirectionLent,
	"kasih utang": model.DebtDirectionLent, "kasih hutang": model.DebtDirectionLent,

	// Borrowed: I borrow money from someone.
	"borrowed": model.DebtDirectionBorrowed, "borrow": model.DebtDirectionBorrowed,
	"借入": model.DebtDirectionBorrowed, "欠": model.DebtDirectionBorrowed,
	"pinjam": model.DebtDirectionBorrowed, "pinjem": model.DebtDirectionBorrowed,
	"minjam": model.DebtDirectionBorrowed, "minjem": model.DebtDirectionBorrowed,
	"meminjam":   model.DebtDirectionBorrowed,
	"dipinjamin": model.DebtDirectionBorrowed, "dipinjemin": model.DebtDirectionBorrowed,
	"dipinjamkan": model.DebtDirectionBorrowed, "dipinjemkan": model.DebtDirectionBorrowed,
	"hutang": model.DebtDirectionBorrowed, "utang": model.DebtDirectionBorrowed,
	"ngutang": model.DebtDirectionBorrowed, "kasbon": model.DebtDirectionBorrowed,
	"dikasih pinjam": model.DebtDirectionBorrowed, "dikasih pinjem": model.DebtDirectionBorrowed,
	"dikasi pinjam": model.DebtDirectionBorrowed, "dikasi pinjem": model.DebtDirectionBorrowed,
}

// parseDebtDirection reads the lending or borrowing phrase at the start of fields and
// returns its direction and how many words it used.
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

// ParseDebtQuickEntry parses single-line lending/borrowing messages such as:
//   - "lent Alex 500 dinner" / "lent 500 Alex dinner"
//   - "borrowed Bob 300 taxi"
//   - "借出 Alex 500 晚餐" / "借入 Bob 300 計程車"
//   - "pinjamkan Alex 500 makan" / "pinjam Bob 300 taksi"
//   - "pinjemin Alex 500" / "kasih pinjam Alex 500" / "kasbon 300 Bob"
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

	rest := fields[words:]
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
		person := strings.TrimSpace(rest[1])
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
