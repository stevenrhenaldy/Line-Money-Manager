package mcpserver

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
)

const (
	maxListedTransactions = 200
	defaultSearchResults  = 20
	maxSearchResults      = 50
	maxQueryRunes         = 100
)

type listTransactionsInput struct {
	monthInput
	Type     string `json:"type,omitempty" jsonschema:"income or expense; both if left out"`
	Category string `json:"category,omitempty" jsonschema:"exact category name from list_categories"`
}

type listTransactionsOutput struct {
	ledgerInfo
	Year          int           `json:"year"`
	Month         int           `json:"month"`
	MatchingCount int           `json:"matching_count" jsonschema:"how many transactions match, including any that are not listed"`
	TotalIncome   float64       `json:"total_income" jsonschema:"income of all matching transactions"`
	TotalExpense  float64       `json:"total_expense" jsonschema:"expense of all matching transactions"`
	Truncated     bool          `json:"truncated" jsonschema:"true when only the first transactions are listed"`
	Transactions  []transaction `json:"transactions"`
}

func listTransactions(ctx context.Context, sess *session, in listTransactionsInput) (listTransactionsOutput, error) {
	var out listTransactionsOutput
	if err := in.validate(); err != nil {
		return out, err
	}
	txType, err := parseType(in.Type)
	if err != nil {
		return out, err
	}
	categoryID, err := sess.findCategory(ctx, in.Category, txType)
	if err != nil {
		return out, err
	}
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	monthly, err := sess.services.Transactions.ListMonthly(ctx, sess.userID, in.Year, in.Month)
	if err != nil {
		return out, err
	}

	out = listTransactionsOutput{
		ledgerInfo:   ledger,
		Year:         monthly.Summary.Year,
		Month:        monthly.Summary.Month,
		Transactions: []transaction{},
	}
	var income, expense money.Cents
	for _, day := range monthly.Days {
		for _, item := range day.Items {
			if txType != nil && item.Type != *txType {
				continue
			}
			if categoryID != nil && (item.CategoryID == nil || *item.CategoryID != *categoryID) {
				continue
			}
			if item.Type == model.TypeIncome {
				income += money.FromFloat(item.Amount)
			} else {
				expense += money.FromFloat(item.Amount)
			}
			out.MatchingCount++
			if len(out.Transactions) < maxListedTransactions {
				out.Transactions = append(out.Transactions, toTransaction(item))
			}
		}
	}
	out.TotalIncome = income.Float64()
	out.TotalExpense = expense.Float64()
	out.Truncated = out.MatchingCount > len(out.Transactions)
	return out, nil
}

type searchTransactionsInput struct {
	Query    string `json:"query" jsonschema:"words to look for in notes, tags and categories"`
	Type     string `json:"type,omitempty" jsonschema:"income or expense; both if left out"`
	Category string `json:"category,omitempty" jsonschema:"exact category name from list_categories"`
	Limit    int    `json:"limit,omitempty" jsonschema:"1 to 50; 20 if left out"`
}

type searchTransactionsOutput struct {
	ledgerInfo
	Query        string        `json:"query"`
	LimitReached bool          `json:"limit_reached" jsonschema:"true when there may be more results"`
	Transactions []transaction `json:"transactions"`
}

func searchTransactions(ctx context.Context, sess *session, in searchTransactionsInput) (searchTransactionsOutput, error) {
	var out searchTransactionsOutput
	query := strings.TrimSpace(in.Query)
	if query == "" || utf8.RuneCountInString(query) > maxQueryRunes {
		return out, inputError("query must be 1 to 100 characters")
	}
	limit := in.Limit
	if limit == 0 {
		limit = defaultSearchResults
	}
	if limit < 1 || limit > maxSearchResults {
		return out, inputError("limit must be 1 to 50")
	}
	txType, err := parseType(in.Type)
	if err != nil {
		return out, err
	}
	categoryID, err := sess.findCategory(ctx, in.Category, txType)
	if err != nil {
		return out, err
	}
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	found, err := sess.services.Transactions.Search(ctx, sess.userID, query, txType, categoryID, limit)
	if err != nil {
		return out, err
	}
	return searchTransactionsOutput{
		ledgerInfo:   ledger,
		Query:        query,
		LimitReached: len(found.Items) >= limit,
		Transactions: toTransactions(found.Items),
	}, nil
}

func (in monthInput) validate() error {
	if in.Year != 0 && (in.Year < 2000 || in.Year > 2100) {
		return inputError("year must be 2000 to 2100")
	}
	if in.Month != 0 && (in.Month < 1 || in.Month > 12) {
		return inputError("month must be 1 to 12")
	}
	return nil
}

func parseType(name string) (*model.TransactionType, error) {
	var t model.TransactionType
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "":
		return nil, nil
	case "income":
		t = model.TypeIncome
	case "expense":
		t = model.TypeExpense
	default:
		return nil, inputError("type must be income or expense")
	}
	return &t, nil
}

// findCategory looks a name up among the categories this user can see.
func (sess *session) findCategory(ctx context.Context, name string, txType *model.TransactionType) (*uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	categories, err := sess.services.Categories.ListForUser(ctx, sess.userID, txType)
	if err != nil {
		return nil, err
	}
	var found *uuid.UUID
	for _, category := range categories {
		if !strings.EqualFold(category.Name, name) {
			continue
		}
		if found != nil {
			return nil, inputError("more than one category has this name; set type to income or expense as well")
		}
		found = &category.ID
	}
	if found == nil {
		return nil, inputError("no such category; use a name from list_categories")
	}
	return found, nil
}
