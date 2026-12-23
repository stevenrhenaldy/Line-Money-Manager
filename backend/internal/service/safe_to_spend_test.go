package service

import (
	"testing"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

func TestSafeToSpend(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, time.December, d, 0, 0, 0, 0, time.UTC) }
	monthly := func(amount float64, next time.Time) model.RecurringTransaction {
		return model.RecurringTransaction{
			Type: model.TypeExpense, Amount: amount, Frequency: "monthly",
			DayOfMonth: int16(next.Day()), NextRunDate: next, Active: true,
		}
	}
	weekly := monthly(100, day(24)) // a Thursday: due on the 24th and the 31st
	weekly.Frequency, weekly.DayOfWeek = "weekly", int16(time.Thursday)
	paused := monthly(999, day(28))
	paused.Active = false
	income := monthly(5000, day(28))
	income.Type = model.TypeIncome
	nextMonth := monthly(999, time.Date(2027, time.January, 5, 0, 0, 0, 0, time.UTC))

	tests := []struct {
		name      string
		remaining float64
		rules     []model.RecurringTransaction
		today     time.Time
		decimals  int
		want      dto.SafeToSpend
	}{
		{"no bills", 3780, nil, day(23), 0, dto.SafeToSpend{Amount: 3780, PerDay: 420, DaysLeft: 9}},
		{
			"only active expenses due this month count", 5280,
			[]model.RecurringTransaction{monthly(1300, day(28)), weekly, paused, income, nextMonth}, day(23), 0,
			dto.SafeToSpend{UpcomingBills: 1500, Amount: 3780, PerDay: 420, DaysLeft: 9},
		},
		{"rounded down to whole units", 100, nil, day(23), 0, dto.SafeToSpend{Amount: 100, PerDay: 11, DaysLeft: 9}},
		{"rounded down to cents", 100, nil, day(23), 2, dto.SafeToSpend{Amount: 100, PerDay: 11.11, DaysLeft: 9}},
		{
			"bills do not fit", 700, []model.RecurringTransaction{monthly(1500, day(28))}, day(23), 0,
			dto.SafeToSpend{UpcomingBills: 1500, Amount: -800, DaysLeft: 9},
		},
		{"last day", 50, nil, day(31), 0, dto.SafeToSpend{Amount: 50, PerDay: 50, DaysLeft: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeToSpend(tt.remaining, tt.rules, tt.today, tt.decimals); *got != tt.want {
				t.Fatalf("got %+v, want %+v", *got, tt.want)
			}
		})
	}
}
