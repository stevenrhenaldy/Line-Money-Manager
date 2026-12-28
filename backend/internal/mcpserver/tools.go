package mcpserver

import "github.com/modelcontextprotocol/go-sdk/mcp"

func (s *Server) addTools(server *mcp.Server, sess *session) {
	addReadTool(server, sess, "list_transactions", "List transactions",
		"List one month's transactions with their totals, optionally of one type or category. "+
			"For totals per category use get_monthly_analytics.",
		listTransactions)
	addReadTool(server, sess, "search_transactions", "Search transactions",
		"Find transactions of any month by words in their note, such as a shop or product.",
		searchTransactions)
	addReadTool(server, sess, "get_monthly_analytics", "Monthly analytics",
		"Totals of one month, the change from the month before, spending and income per category, and the largest expenses.",
		monthlyAnalytics)
	addReadTool(server, sess, "get_spending_trends", "Spending trends",
		"Income, expense and balance per month for up to 12 months.",
		spendingTrends)
	addReadTool(server, sess, "get_budget_status", "Budget status",
		"Budgets of one month with what is spent and left and, for the current month, what is safe to spend.",
		budgetStatus)
	addReadTool(server, sess, "list_recurring_transactions", "Recurring transactions",
		"Bills and income that repeat weekly or monthly, with their next date.",
		listRecurring)
	addReadTool(server, sess, "list_categories", "Categories",
		"Names of the user's categories, for the category filter of the other tools.",
		listCategories)
}
