package mcpserver

import (
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

// The answers have their own types instead of the web API's, so a field added there is never
// sent to an assistant by accident.

type ledgerInfo struct {
	Ledger   string `json:"ledger" jsonschema:"name of the ledger that is open in the app"`
	Currency string `json:"currency" jsonschema:"ISO currency code of every amount"`
}

type monthInput struct {
	Year  int `json:"year,omitempty" jsonschema:"2000 to 2100; the current year if left out"`
	Month int `json:"month,omitempty" jsonschema:"1 to 12; the current month if left out"`
}

type transaction struct {
	Date     string   `json:"date"`
	Type     string   `json:"type" jsonschema:"income or expense"`
	Category string   `json:"category"`
	Amount   float64  `json:"amount"`
	Note     string   `json:"note"`
	Tags     []string `json:"tags"`
}

type categoryTotal struct {
	Category   string  `json:"category"`
	Amount     float64 `json:"amount"`
	Percentage float64 `json:"percentage"`
	Count      int     `json:"count"`
}

type budgetLine struct {
	Category  string  `json:"category,omitempty"`
	Limit     float64 `json:"limit"`
	Spent     float64 `json:"spent"`
	Remaining float64 `json:"remaining"`
	Percent   float64 `json:"percent"`
	Status    string  `json:"status"`
}

func typeName(t model.TransactionType) string {
	if t == model.TypeIncome {
		return "income"
	}
	return "expense"
}

func toTransaction(item dto.TransactionItem) transaction {
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	return transaction{
		Date:     item.Date,
		Type:     typeName(item.Type),
		Category: item.CategoryName,
		Amount:   item.Amount,
		Note:     item.Note,
		Tags:     tags,
	}
}

func toTransactions(items []dto.TransactionItem) []transaction {
	out := make([]transaction, 0, len(items))
	for _, item := range items {
		out = append(out, toTransaction(item))
	}
	return out
}

func toCategoryTotals(items []dto.CategoryBreakdownItem) []categoryTotal {
	out := make([]categoryTotal, 0, len(items))
	for _, item := range items {
		out = append(out, categoryTotal{
			Category:   item.CategoryName,
			Amount:     item.Amount,
			Percentage: item.Percentage,
			Count:      item.Count,
		})
	}
	return out
}

func toBudgetLine(item dto.BudgetStatusItem) budgetLine {
	return budgetLine{
		Category:  item.CategoryName,
		Limit:     item.Limit,
		Spent:     item.Spent,
		Remaining: item.Remaining,
		Percent:   item.Percent,
		Status:    item.Status,
	}
}
