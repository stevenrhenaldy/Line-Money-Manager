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

func parseDebtDirectionVerb(tok string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "lent", "lend", "借出", "借給", "pinjamkan", "piutang":
		return model.DebtDirectionLent, true
	case "borrowed", "borrow", "借入", "欠", "pinjam", "hutang":
		return model.DebtDirectionBorrowed, true
	default:
		return "", false
	}
}

// ParseDebtQuickEntry parses single-line lending/borrowing messages such as:
//   - "lent Alex 500 dinner" / "lent 500 Alex dinner"
//   - "borrowed Bob 300 taxi"
//   - "借出 Alex 500 晚餐" / "借入 Bob 300 計程車"
//   - "pinjamkan Alex 500 makan" / "pinjam Bob 300 taksi"
func ParseDebtQuickEntry(text string) (*DebtQuickEntry, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}

	fields := strings.Fields(trimmed)
	if len(fields) < 3 {
		return nil, false
	}

	dir, ok := parseDebtDirectionVerb(fields[0])
	if !ok {
		return nil, false
	}

	rest := fields[1:]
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
