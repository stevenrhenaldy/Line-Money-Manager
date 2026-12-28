package mcpserver

import (
	"context"
	"errors"
)

type analyticsOutput struct {
	ledgerInfo
	Year              int             `json:"year"`
	Month             int             `json:"month"`
	IsCurrentMonth    bool            `json:"is_current_month" jsonschema:"true when the month is not over yet"`
	Income            float64         `json:"income"`
	Expense           float64         `json:"expense"`
	Balance           float64         `json:"balance"`
	SavingsRate       *float64        `json:"savings_rate" jsonschema:"percent of income not spent"`
	PreviousIncome    float64         `json:"previous_income" jsonschema:"whole previous month"`
	PreviousExpense   float64         `json:"previous_expense" jsonschema:"whole previous month"`
	IncomeChange      *float64        `json:"income_change_percent" jsonschema:"compared with the previous month"`
	ExpenseChange     *float64        `json:"expense_change_percent" jsonschema:"compared with the previous month"`
	DailyAvgExpense   float64         `json:"daily_average_expense"`
	ProjectedExpense  *float64        `json:"projected_expense" jsonschema:"estimate for the whole month, only for the current month"`
	TransactionCount  int             `json:"transaction_count"`
	ExpenseCategories []categoryTotal `json:"expense_categories"`
	IncomeCategories  []categoryTotal `json:"income_categories"`
	TopExpenses       []transaction   `json:"top_expenses"`
}

func monthlyAnalytics(ctx context.Context, sess *session, in monthInput) (analyticsOutput, error) {
	var out analyticsOutput
	if err := in.validate(); err != nil {
		return out, err
	}
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	report, err := sess.services.Transactions.GetAnalytics(ctx, sess.userID, in.Year, in.Month)
	if err != nil {
		return out, err
	}
	return analyticsOutput{
		ledgerInfo:        ledger,
		Year:              report.Year,
		Month:             report.Month,
		IsCurrentMonth:    report.IsCurrentMonth,
		Income:            report.Summary.Income,
		Expense:           report.Summary.Expense,
		Balance:           report.Summary.Balance,
		SavingsRate:       report.Summary.SavingsRate,
		PreviousIncome:    report.Summary.PrevIncome,
		PreviousExpense:   report.Summary.PrevExpense,
		IncomeChange:      report.Summary.IncomeMoMPct,
		ExpenseChange:     report.Summary.ExpenseMoMPct,
		DailyAvgExpense:   report.Summary.DailyAvgExpense,
		ProjectedExpense:  report.Summary.ProjectedExpense,
		TransactionCount:  report.Summary.TransactionCount,
		ExpenseCategories: toCategoryTotals(report.ExpenseCategories),
		IncomeCategories:  toCategoryTotals(report.IncomeCategories),
		TopExpenses:       toTransactions(report.TopExpenses),
	}, nil
}

type trendsInput struct {
	Months int `json:"months,omitempty" jsonschema:"how many months, 1 to 12, ending with the current one; 6 if left out"`
}

type trendPoint struct {
	Year    int     `json:"year"`
	Month   int     `json:"month"`
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
	Balance float64 `json:"balance"`
}

type trendsOutput struct {
	ledgerInfo
	Months []trendPoint `json:"months"`
}

func spendingTrends(ctx context.Context, sess *session, in trendsInput) (trendsOutput, error) {
	var out trendsOutput
	if in.Months < 0 || in.Months > 12 {
		return out, inputError("months must be 1 to 12")
	}
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	trends, err := sess.services.Transactions.GetTrends(ctx, sess.userID, in.Months)
	if err != nil {
		return out, err
	}
	out = trendsOutput{ledgerInfo: ledger, Months: make([]trendPoint, 0, len(trends.Months))}
	for _, m := range trends.Months {
		out.Months = append(out.Months, trendPoint{Year: m.Year, Month: m.Month, Income: m.Income, Expense: m.Expense, Balance: m.Balance})
	}
	return out, nil
}

type safeToSpend struct {
	Amount        float64 `json:"amount" jsonschema:"left of the overall budget after upcoming bills; negative when they no longer fit"`
	PerDay        float64 `json:"per_day"`
	DaysLeft      int     `json:"days_left" jsonschema:"including today"`
	UpcomingBills float64 `json:"upcoming_bills"`
}

type budgetOutput struct {
	ledgerInfo
	Year        int          `json:"year"`
	Month       int          `json:"month"`
	Overall     *budgetLine  `json:"overall" jsonschema:"null when there is no overall budget"`
	Categories  []budgetLine `json:"categories"`
	SafeToSpend *safeToSpend `json:"safe_to_spend" jsonschema:"only for the current month with an overall budget"`
}

func budgetStatus(ctx context.Context, sess *session, in monthInput) (budgetOutput, error) {
	var out budgetOutput
	if err := in.validate(); err != nil {
		return out, err
	}
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	status, err := sess.services.Budgets.GetStatus(ctx, sess.userID, in.Year, in.Month)
	if err != nil {
		return out, err
	}
	out = budgetOutput{
		ledgerInfo: ledger,
		Year:       status.Year,
		Month:      status.Month,
		Categories: make([]budgetLine, 0, len(status.Categories)),
	}
	if status.Overall != nil {
		overall := toBudgetLine(*status.Overall)
		out.Overall = &overall
	}
	for _, item := range status.Categories {
		out.Categories = append(out.Categories, toBudgetLine(item))
	}
	if s := status.SafeToSpend; s != nil {
		out.SafeToSpend = &safeToSpend{Amount: s.Amount, PerDay: s.PerDay, DaysLeft: s.DaysLeft, UpcomingBills: s.UpcomingBills}
	}
	return out, nil
}

type noInput struct{}

type recurringItem struct {
	Type      string  `json:"type" jsonschema:"income or expense"`
	Category  string  `json:"category"`
	Amount    float64 `json:"amount"`
	Note      string  `json:"note"`
	Frequency string  `json:"frequency" jsonschema:"weekly or monthly"`
	NextDate  string  `json:"next_date"`
	Active    bool    `json:"active" jsonschema:"false when paused"`
}

type recurringOutput struct {
	ledgerInfo
	Recurring []recurringItem `json:"recurring"`
}

func listRecurring(ctx context.Context, sess *session, _ noInput) (recurringOutput, error) {
	var out recurringOutput
	ledger, err := sess.ledger(ctx)
	if err != nil {
		return out, err
	}
	items, err := sess.services.Recurring.List(ctx, sess.userID)
	if err != nil {
		return out, err
	}
	out = recurringOutput{ledgerInfo: ledger, Recurring: make([]recurringItem, 0, len(items))}
	for _, item := range items {
		out.Recurring = append(out.Recurring, recurringItem{
			Type:      typeName(item.Type),
			Category:  item.CategoryName,
			Amount:    item.Amount,
			Note:      item.Note,
			Frequency: item.Frequency,
			NextDate:  item.NextRunDate,
			Active:    item.Active,
		})
	}
	return out, nil
}

type categoryItem struct {
	Name string `json:"name"`
	Type string `json:"type" jsonschema:"income or expense"`
}

type categoriesOutput struct {
	Categories []categoryItem `json:"categories"`
}

func listCategories(ctx context.Context, sess *session, _ noInput) (categoriesOutput, error) {
	categories, err := sess.services.Categories.ListForUser(ctx, sess.userID, nil)
	if err != nil {
		return categoriesOutput{}, err
	}
	out := categoriesOutput{Categories: make([]categoryItem, 0, len(categories))}
	for _, category := range categories {
		out.Categories = append(out.Categories, categoryItem{Name: category.Name, Type: typeName(category.Type)})
	}
	return out, nil
}

// ledger names the ledger that the services read from.
func (sess *session) ledger(ctx context.Context) (ledgerInfo, error) {
	list, err := sess.services.Ledgers.List(ctx, sess.userID)
	if err != nil {
		return ledgerInfo{}, err
	}
	for _, item := range list.Ledgers {
		if item.Active {
			return ledgerInfo{Ledger: item.DisplayName, Currency: item.CurrencyCode}, nil
		}
	}
	return ledgerInfo{}, errors.New("the user has no active ledger")
}
