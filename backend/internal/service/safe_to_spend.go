package service

import (
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
)

// safeToSpend spreads what is left of the monthly budget, after the bills still to come, over the
// days left in the month. today is a date at midnight UTC, see dateOnly.
func safeToSpend(remaining float64, rules []model.RecurringTransaction, today time.Time, decimals int) *dto.SafeToSpend {
	monthEnd := time.Date(today.Year(), today.Month(), daysInMonth(today.Year(), today.Month()), 0, 0, 0, 0, time.UTC)
	daysLeft := monthEnd.Day() - today.Day() + 1

	bills := upcomingBills(rules, today, monthEnd)
	amount := money.FromFloat(remaining) - bills

	perDay := money.Cents(0)
	if amount > 0 {
		perDay = amount / money.Cents(daysLeft)
		if decimals == 0 {
			perDay -= perDay % 100
		}
	}
	return &dto.SafeToSpend{
		UpcomingBills: bills.Float64(),
		Amount:        amount.Float64(),
		PerDay:        perDay.Float64(),
		DaysLeft:      daysLeft,
	}
}

// upcomingBills adds up the active recurring expenses not yet logged this month. A rule's
// NextRunDate moves on when it is logged, so nothing is counted twice.
func upcomingBills(rules []model.RecurringTransaction, today, monthEnd time.Time) money.Cents {
	monthStart := today.AddDate(0, 0, 1-today.Day())
	var total money.Cents
	for _, rule := range rules {
		if !rule.Active || rule.Type != model.TypeExpense {
			continue
		}
		for due := dateOnly(rule.NextRunDate); !due.After(monthEnd); {
			if !due.Before(monthStart) {
				total += money.FromFloat(rule.Amount)
			}
			due = ComputeNextRunDate(rule.Frequency, int(rule.DayOfWeek), int(rule.DayOfMonth), due.AddDate(0, 0, 1))
		}
	}
	return total
}
