package service

import (
	"bytes"
	"context"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func round2(v float64) float64 {
	return money.Round2(v)
}

func ptrFloat(v float64) *float64 {
	return &v
}

var (
	ErrForbidden   = errors.New("forbidden")
	ErrInvalidDate = errors.New("invalid date format, expected YYYY-MM-DD")
	// ErrLedgerUnavailable is returned when moving a transaction to a ledger that does
	// not exist, belongs to someone else or is archived.
	ErrLedgerUnavailable = errors.New("that ledger is not available")
)

type transactionRepository interface {
	Create(ctx context.Context, tx *model.Transaction) error
	FindByID(ctx context.Context, id uuid.UUID) (*model.Transaction, error)
	ListCompletedByMonth(ctx context.Context, userID, ledgerID uuid.UUID, year, month int) ([]model.Transaction, error)
	UpdateFields(ctx context.Context, id uuid.UUID, fields map[string]any) error
	DeleteByID(ctx context.Context, id uuid.UUID) (int64, error)
	SearchCompleted(ctx context.Context, userID, ledgerID uuid.UUID, query string, txType *model.TransactionType, categoryID *uuid.UUID, limit int) ([]model.Transaction, error)
	GetMonthlyAggregates(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]repository.MonthlyAggregateRow, error)
	GetCategoryExpenseAggregates(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]repository.CategoryAggregateRow, error)
}

type userFinder interface {
	FindByID(ctx context.Context, id uuid.UUID) (*model.User, error)
}

// ownedLedgerFinder finds a ledger only if it belongs to the user.
type ownedLedgerFinder interface {
	FindOwned(ctx context.Context, userID, ledgerID uuid.UUID) (*model.Ledger, error)
}

type categoryFinder interface {
	FindCategoryByID(ctx context.Context, id uuid.UUID) (*model.Category, error)
}

type TransactionService struct {
	txRepo         transactionRepository
	userRepo       userFinder
	catFinder      categoryFinder
	catLister      userCategoryLister
	receiptScanner receiptScanner
	merchantRules  merchantRuleStore
	ledgerFinder   ownedLedgerFinder
	searchSvc      *SearchService
	photoFinder    photoFinder
}

// photoFinder tells which of a user's transactions have a photo.
type photoFinder interface {
	TransactionsWithPhotos(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error)
}

func NewTransactionService(txRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *TransactionService {
	svc := &TransactionService{}
	if txRepo != nil {
		svc.txRepo = txRepo
	}
	if userRepo != nil {
		svc.userRepo = userRepo
	}
	return svc
}

// SetSearchService wires optional Meilisearch indexing and search into TransactionService.
func (s *TransactionService) SetSearchService(searchSvc *SearchService) {
	s.searchSvc = searchSvc
}

// SetCategoryFinder wires optional category ownership and type validation into TransactionService.
// SetLedgerFinder enables moving transactions to another ledger on update.
func (s *TransactionService) SetLedgerFinder(lf ownedLedgerFinder) {
	s.ledgerFinder = lf
}

func (s *TransactionService) SetCategoryFinder(cf categoryFinder) {
	s.catFinder = cf
}

// SetCategoryLister wires category listing for receipt auto-categorization.
func (s *TransactionService) SetCategoryLister(cl userCategoryLister) {
	s.catLister = cl
}

// SetPhotoFinder wires the photo icon in transaction lists.
func (s *TransactionService) SetPhotoFinder(pf photoFinder) {
	s.photoFinder = pf
}

// photoLookup returns the user's transactions with a photo. The icon is only a hint, so when it
// cannot be loaded the list still works without it.
func (s *TransactionService) photoLookup(ctx context.Context, userID uuid.UUID) map[uuid.UUID]bool {
	if s.photoFinder == nil {
		return nil
	}
	withPhotos, err := s.photoFinder.TransactionsWithPhotos(ctx, userID)
	if err != nil {
		slog.Warn("photo lookup failed", "user_id", userID, "error", err)
		return nil
	}
	return withPhotos
}

// SetReceiptScanner wires the receipt OCR/QR scanner for LIFF receipt uploads.
func (s *TransactionService) SetReceiptScanner(rs receiptScanner) {
	s.receiptScanner = rs
}

// SetMerchantRuleService wires learned merchant-to-category rules into TransactionService.
func (s *TransactionService) SetMerchantRuleService(mr merchantRuleStore) {
	s.merchantRules = mr
}

func (s *TransactionService) validateCategoryForUser(ctx context.Context, userID, categoryID uuid.UUID, txType model.TransactionType) error {
	if s.catFinder == nil {
		return nil
	}
	cat, err := s.catFinder.FindCategoryByID(ctx, categoryID)
	if err != nil {
		return err
	}
	if cat.UserID != nil && *cat.UserID != userID {
		return ErrForbidden
	}
	if cat.Type != txType {
		return ErrInvalidCategoryType
	}
	return nil
}

func (s *TransactionService) ListMonthly(ctx context.Context, userID uuid.UUID, year, month int) (*dto.MonthlyTransactionsResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if year == 0 || month == 0 {
		now := user.Now()
		if year == 0 {
			year = now.Year()
		}
		if month == 0 {
			month = int(now.Month())
		}
	}
	symbol := user.CurrencySymbol()
	decimals := user.CurrencyDecimals()

	items, err := s.txRepo.ListCompletedByMonth(ctx, userID, user.LedgerID(), year, month)
	if err != nil {
		return nil, err
	}

	withPhotos := s.photoLookup(ctx, userID)
	var totalIncome, totalExpense money.Cents
	dayIndex := make(map[string]int)
	dayTotals := make([][2]money.Cents, 0)
	days := make([]dto.DailyTransactionGroup, 0)

	for _, tx := range items {
		item := toTransactionItem(tx, symbol, decimals)
		item.HasPhoto = withPhotos[tx.ID]

		idx, exists := dayIndex[item.Date]
		if !exists {
			idx = len(days)
			dayIndex[item.Date] = idx
			dayTotals = append(dayTotals, [2]money.Cents{})
			days = append(days, dto.DailyTransactionGroup{
				Date:             item.Date,
				CurrencySymbol:   symbol,
				CurrencyDecimals: decimals,
				Items:            make([]dto.TransactionItem, 0),
			})
		}

		amt := money.FromFloat(tx.Amount)
		if tx.Type == model.TypeIncome {
			totalIncome += amt
			dayTotals[idx][0] += amt
		} else {
			totalExpense += amt
			dayTotals[idx][1] += amt
		}

		days[idx].Items = append(days[idx].Items, item)
	}

	for i := range days {
		days[i].Income = dayTotals[i][0].Float64()
		days[i].Expense = dayTotals[i][1].Float64()
	}

	return &dto.MonthlyTransactionsResponse{
		Summary: dto.MonthlySummary{
			Year:             year,
			Month:            month,
			Income:           totalIncome.Float64(),
			Expense:          totalExpense.Float64(),
			Balance:          (totalIncome - totalExpense).Float64(),
			CurrencySymbol:   symbol,
			CurrencyDecimals: decimals,
		},
		Days: days,
	}, nil
}

// GetTrends returns chronological monthly income, expense, and balance totals for the trailing months (1..12, default 6).
func (s *TransactionService) GetTrends(ctx context.Context, userID uuid.UUID, months int) (*dto.MonthlyTrendsResponse, error) {
	if months <= 0 {
		months = 6
	} else if months > 12 {
		months = 12
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	now := user.Now()
	endMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	startMonth := endMonthStart.AddDate(0, -(months - 1), 0)
	endExclusive := endMonthStart.AddDate(0, 1, 0)

	rows, err := s.txRepo.GetMonthlyAggregates(ctx, userID, user.LedgerID(), startMonth, endExclusive)
	if err != nil {
		return nil, err
	}

	type yearMonth struct {
		year  int
		month int
	}
	totals := make(map[yearMonth][2]money.Cents, len(rows))
	for _, row := range rows {
		key := yearMonth{year: row.Year, month: row.Month}
		vals := totals[key]
		amt := money.FromFloat(row.Total)
		switch row.Type {
		case model.TypeIncome:
			vals[0] += amt
		case model.TypeExpense:
			vals[1] += amt
		}
		totals[key] = vals
	}

	points := make([]dto.MonthlyTrendPoint, 0, months)
	for i := 0; i < months; i++ {
		cur := startMonth.AddDate(0, i, 0)
		y, m := cur.Year(), int(cur.Month())
		vals := totals[yearMonth{year: y, month: m}]
		income := vals[0].Float64()
		expense := vals[1].Float64()
		points = append(points, dto.MonthlyTrendPoint{
			Year:    y,
			Month:   m,
			Income:  income,
			Expense: expense,
			Balance: (vals[0] - vals[1]).Float64(),
		})
	}

	return &dto.MonthlyTrendsResponse{
		CurrencySymbol:   user.CurrencySymbol(),
		CurrencyDecimals: user.CurrencyDecimals(),
		Months:           points,
	}, nil
}

// GetAnalytics returns comprehensive monthly analytics, daily series, weekday/weekend spending stats,
// category breakdowns, trailing 3-month category trends, and top expenses for the given month.
func (s *TransactionService) GetAnalytics(ctx context.Context, userID uuid.UUID, year, month int) (*dto.AnalyticsResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	now := user.Now()
	if year == 0 {
		year = now.Year()
	}
	if month == 0 {
		month = int(now.Month())
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	isCurrentMonth := year == now.Year() && month == int(now.Month())
	elapsedDays := daysInMonth
	if isCurrentMonth {
		elapsedDays = now.Day()
	} else if year > now.Year() || (year == now.Year() && month > int(now.Month())) {
		elapsedDays = 0
	}

	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	prevMonthStart := monthStart.AddDate(0, -1, 0)
	trailingStart := monthStart.AddDate(0, -3, 0)

	items, err := s.txRepo.ListCompletedByMonth(ctx, userID, user.LedgerID(), year, month)
	if err != nil {
		return nil, err
	}
	prevRows, err := s.txRepo.GetMonthlyAggregates(ctx, userID, user.LedgerID(), prevMonthStart, monthStart)
	if err != nil {
		return nil, err
	}
	trailingRows, err := s.txRepo.GetCategoryExpenseAggregates(ctx, userID, user.LedgerID(), trailingStart, monthStart)
	if err != nil {
		return nil, err
	}

	var totalIncome, totalExpense money.Cents
	dailyIncome := make([]money.Cents, daysInMonth+1)
	dailyExpense := make([]money.Cents, daysInMonth+1)
	var weekdayExpense [7]money.Cents

	expenseCatAcc := make(map[string]*categoryAcc)
	incomeCatAcc := make(map[string]*categoryAcc)
	expenseTxs := make([]model.Transaction, 0)

	for _, tx := range items {
		amt := money.FromFloat(tx.Amount)
		switch tx.Type {
		case model.TypeIncome:
			totalIncome += amt
			if tx.Date != nil {
				d := tx.Date.Day()
				if d >= 1 && d <= daysInMonth {
					dailyIncome[d] += amt
				}
			}
			accumulateCategory(incomeCatAcc, tx)
		case model.TypeExpense:
			totalExpense += amt
			if tx.Date != nil {
				d := tx.Date.Day()
				if d >= 1 && d <= daysInMonth {
					dailyExpense[d] += amt
				}
				wd := int(tx.Date.Weekday())
				weekdayExpense[wd] += amt
			}
			accumulateCategory(expenseCatAcc, tx)
			expenseTxs = append(expenseTxs, tx)
		}
	}

	income := totalIncome.Float64()
	expense := totalExpense.Float64()
	balance := (totalIncome - totalExpense).Float64()

	var prevIncomeCents, prevExpenseCents money.Cents
	for _, row := range prevRows {
		amt := money.FromFloat(row.Total)
		switch row.Type {
		case model.TypeIncome:
			prevIncomeCents += amt
		case model.TypeExpense:
			prevExpenseCents += amt
		}
	}
	prevIncome := prevIncomeCents.Float64()
	prevExpense := prevExpenseCents.Float64()
	prevBalance := (prevIncomeCents - prevExpenseCents).Float64()

	var dailyAvgExpense float64
	if elapsedDays > 0 {
		dailyAvgExpense = round2(expense / float64(elapsedDays))
	}
	var projectedExpense *float64
	if isCurrentMonth && elapsedDays > 0 {
		projectedExpense = ptrFloat(round2(dailyAvgExpense * float64(daysInMonth)))
	}

	dailySeries := make([]dto.DailyAnalyticsPoint, 0, daysInMonth)
	var runningBalance money.Cents
	for d := 1; d <= daysInMonth; d++ {
		dayDate := time.Date(year, time.Month(month), d, 0, 0, 0, 0, time.UTC)
		dayInc := dailyIncome[d].Float64()
		dayExp := dailyExpense[d].Float64()
		netCents := dailyIncome[d] - dailyExpense[d]
		runningBalance += netCents
		dailySeries = append(dailySeries, dto.DailyAnalyticsPoint{
			Date:              dayDate.Format("2006-01-02"),
			Day:               d,
			Weekday:           int(dayDate.Weekday()),
			Income:            dayInc,
			Expense:           dayExp,
			Net:               netCents.Float64(),
			CumulativeBalance: runningBalance.Float64(),
		})
	}

	weekdayStats, weekdayAvgExpense, weekendAvgExpense := buildWeekdayStats(year, month, elapsedDays, weekdayExpense)
	expenseCategories := buildCategoryBreakdown(expenseCatAcc, expense)
	incomeCategories := buildCategoryBreakdown(incomeCatAcc, income)
	categoryTrends := buildCategoryTrends(expenseCategories, trailingRows)

	symbol := user.CurrencySymbol()
	decimals := user.CurrencyDecimals()
	topExpenses := buildTopExpenses(expenseTxs, symbol, decimals, 5)

	return &dto.AnalyticsResponse{
		Year:             year,
		Month:            month,
		DaysInMonth:      daysInMonth,
		ElapsedDays:      elapsedDays,
		IsCurrentMonth:   isCurrentMonth,
		CurrencySymbol:   symbol,
		CurrencyDecimals: decimals,
		Summary: dto.AnalyticsSummary{
			Income:           income,
			Expense:          expense,
			Balance:          balance,
			SavingsRate:      calcSavingsRate(income, expense),
			PrevIncome:       prevIncome,
			PrevExpense:      prevExpense,
			PrevBalance:      prevBalance,
			PrevSavingsRate:  calcSavingsRate(prevIncome, prevExpense),
			IncomeMoMPct:     calcPctChange(income, prevIncome),
			ExpenseMoMPct:    calcPctChange(expense, prevExpense),
			DailyAvgExpense:  dailyAvgExpense,
			ProjectedExpense: projectedExpense,
			TransactionCount: len(items),
		},
		DailySeries:       dailySeries,
		WeekdayStats:      weekdayStats,
		WeekdayAvgExpense: weekdayAvgExpense,
		WeekendAvgExpense: weekendAvgExpense,
		ExpenseCategories: expenseCategories,
		IncomeCategories:  incomeCategories,
		CategoryTrends:    categoryTrends,
		TopExpenses:       topExpenses,
	}, nil
}

type categoryAcc struct {
	categoryID *uuid.UUID
	name       string
	amount     money.Cents
	count      int
}

func accumulateCategory(accMap map[string]*categoryAcc, tx model.Transaction) {
	name := "other expense"
	if tx.Type == model.TypeIncome {
		name = "other income"
	}
	if tx.Category != nil && tx.Category.Name != "" {
		name = tx.Category.Name
	}

	entry, ok := accMap[name]
	if !ok {
		entry = &categoryAcc{
			categoryID: tx.CategoryID,
			name:       name,
		}
		accMap[name] = entry
	} else if entry.categoryID == nil && tx.CategoryID != nil {
		entry.categoryID = tx.CategoryID
	}
	entry.amount += money.FromFloat(tx.Amount)
	entry.count++
}

func buildCategoryBreakdown(accMap map[string]*categoryAcc, total float64) []dto.CategoryBreakdownItem {
	items := make([]dto.CategoryBreakdownItem, 0, len(accMap))
	for _, entry := range accMap {
		amt := entry.amount.Float64()
		var pct float64
		if total > 0 {
			// Not rounded: rounding again for display could turn 13.6 into 13.7.
			pct = amt / total * 100
		}
		items = append(items, dto.CategoryBreakdownItem{
			CategoryID:   entry.categoryID,
			CategoryName: entry.name,
			Amount:       amt,
			Percentage:   pct,
			Count:        entry.count,
		})
	}
	slices.SortFunc(items, func(a, b dto.CategoryBreakdownItem) int {
		if a.Amount != b.Amount {
			if a.Amount > b.Amount {
				return -1
			}
			return 1
		}
		return strings.Compare(a.CategoryName, b.CategoryName)
	})
	return items
}

func buildWeekdayStats(year, month, elapsedDays int, weekdayTotals [7]money.Cents) ([]dto.WeekdayStat, float64, float64) {
	var dayCounts [7]int
	for d := 1; d <= elapsedDays; d++ {
		wd := int(time.Date(year, time.Month(month), d, 0, 0, 0, 0, time.UTC).Weekday())
		dayCounts[wd]++
	}

	stats := make([]dto.WeekdayStat, 7)
	var monFriTotal, satSunTotal money.Cents
	var monFriDays, satSunDays int

	for wd := 0; wd < 7; wd++ {
		total := weekdayTotals[wd].Float64()
		cnt := dayCounts[wd]
		var avg float64
		if cnt > 0 {
			avg = round2(total / float64(cnt))
		}
		stats[wd] = dto.WeekdayStat{
			Weekday:      wd,
			TotalExpense: total,
			AvgExpense:   avg,
			DayCount:     cnt,
		}
		if wd >= int(time.Monday) && wd <= int(time.Friday) {
			monFriTotal += weekdayTotals[wd]
			monFriDays += cnt
		} else {
			satSunTotal += weekdayTotals[wd]
			satSunDays += cnt
		}
	}

	var weekdayAvg, weekendAvg float64
	if monFriDays > 0 {
		weekdayAvg = round2(monFriTotal.Float64() / float64(monFriDays))
	}
	if satSunDays > 0 {
		weekendAvg = round2(satSunTotal.Float64() / float64(satSunDays))
	}
	return stats, weekdayAvg, weekendAvg
}

func buildCategoryTrends(expenseCategories []dto.CategoryBreakdownItem, trailingRows []repository.CategoryAggregateRow) []dto.CategoryTrendItem {
	trailingMap := make(map[string]float64, len(trailingRows))
	for _, row := range trailingRows {
		trailingMap[row.CategoryName] += row.Total
	}

	limit := len(expenseCategories)
	if limit > 6 {
		limit = 6
	}
	trends := make([]dto.CategoryTrendItem, 0, limit)
	for i := 0; i < limit; i++ {
		cat := expenseCategories[i]
		threeMonthAvg := round2(trailingMap[cat.CategoryName] / 3.0)
		trends = append(trends, dto.CategoryTrendItem{
			CategoryName:  cat.CategoryName,
			CurrentAmount: cat.Amount,
			ThreeMonthAvg: threeMonthAvg,
			ChangePct:     calcPctChange(cat.Amount, threeMonthAvg),
		})
	}
	return trends
}

func buildTopExpenses(expenses []model.Transaction, symbol string, decimals, limit int) []dto.TransactionItem {
	slices.SortFunc(expenses, func(a, b model.Transaction) int {
		if a.Amount != b.Amount {
			if a.Amount > b.Amount {
				return -1
			}
			return 1
		}
		if cmp := compareDatesDesc(a.Date, b.Date); cmp != 0 {
			return cmp
		}
		if cmp := bytes.Compare(b.ID[:], a.ID[:]); cmp != 0 {
			return cmp
		}
		return 0
	})

	if len(expenses) > limit {
		expenses = expenses[:limit]
	}
	top := make([]dto.TransactionItem, 0, len(expenses))
	for _, tx := range expenses {
		top = append(top, toTransactionItem(tx, symbol, decimals))
	}
	return top
}

func compareDatesDesc(a, b *time.Time) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	if a.After(*b) {
		return -1
	}
	if a.Before(*b) {
		return 1
	}
	return 0
}

func calcSavingsRate(income, expense float64) *float64 {
	if income <= 0 {
		return nil
	}
	return ptrFloat(round2((income - expense) / income * 100))
}

func calcPctChange(curr, base float64) *float64 {
	if base <= 0 {
		return nil
	}
	return ptrFloat(round2((curr - base) / base * 100))
}

func toTransactionItem(tx model.Transaction, symbol string, decimals int) dto.TransactionItem {
	dateStr := ""
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006-01-02")
	}
	catName := ""
	if tx.Category != nil {
		catName = tx.Category.Name
	}
	return dto.TransactionItem{
		ID:               tx.ID,
		Type:             tx.Type,
		CategoryID:       tx.CategoryID,
		CategoryName:     catName,
		Amount:           round2(tx.Amount),
		Date:             dateStr,
		Note:             tx.Note,
		CurrencySymbol:   symbol,
		CurrencyDecimals: decimals,
		Tags:             tx.TagList(),
		LedgerID:         tx.LedgerID,
	}
}

func (s *TransactionService) GetOwned(ctx context.Context, userID, txID uuid.UUID) (*dto.TransactionItem, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return nil, err
	}
	if tx.UserID != userID {
		return nil, ErrForbidden
	}

	item := toTransactionItem(*tx, user.CurrencySymbol(), user.CurrencyDecimals())
	return &item, nil
}

func (s *TransactionService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateTransactionRequest) (*model.Transaction, error) {
	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		return nil, ErrInvalidDate
	}
	if err := s.validateCategoryForUser(ctx, userID, req.CategoryID, req.Type); err != nil {
		return nil, err
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	catID := req.CategoryID
	tx := &model.Transaction{
		UserID:     userID,
		LedgerID:   user.LedgerID(),
		Type:       req.Type,
		CategoryID: &catID,
		Amount:     round2(req.Amount),
		Date:       &parsedDate,
		Note:       req.Note,
		Tags:       datatypes.JSON(textutil.EncodeTagsJSON(textutil.MergeTags(req.Tags, req.Note))),
		Reviewed:   true,
		Step:       model.StepCompleteQuick,
	}
	if inv := strings.ToUpper(strings.TrimSpace(req.InvoiceNumber)); inv != "" {
		tx.InvoiceNumber = &inv
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return nil, err
	}
	if req.Type == model.TypeExpense && s.merchantRules != nil {
		if tax := strings.TrimSpace(req.SellerTaxID); tax != "" {
			s.merchantRules.LearnBestEffort(ctx, userID, "tax:"+tax, req.CategoryID)
		}
		if merchant := strings.TrimSpace(req.LearnMerchant); merchant != "" {
			s.merchantRules.LearnBestEffort(ctx, userID, merchant, req.CategoryID)
		}
	}
	if s.searchSvc != nil {
		if loaded, err := s.txRepo.FindByID(ctx, tx.ID); err == nil {
			s.searchSvc.IndexTransactionAsync(loaded)
		} else {
			s.searchSvc.IndexTransactionAsync(tx)
		}
	}
	return tx, nil
}

func (s *TransactionService) UpdateOwned(ctx context.Context, userID, txID uuid.UUID, req dto.UpdateTransactionRequest) error {
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return err
	}
	if tx.UserID != userID {
		return ErrForbidden
	}
	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		return ErrInvalidDate
	}
	if err := s.validateCategoryForUser(ctx, userID, req.CategoryID, req.Type); err != nil {
		return err
	}

	fields := map[string]any{
		"type":        req.Type,
		"date":        parsedDate,
		"category_id": req.CategoryID,
		"reviewed":    true,
		"amount":      round2(req.Amount),
		"note":        req.Note,
		"tags":        datatypes.JSON(textutil.EncodeTagsJSON(textutil.MergeTags(req.Tags, req.Note))),
	}
	if req.LedgerID != nil && *req.LedgerID != tx.LedgerID {
		if err := s.checkMoveTarget(ctx, userID, *req.LedgerID); err != nil {
			return err
		}
		// The amount moves as is: ledgers never convert between currencies.
		fields["ledger_id"] = *req.LedgerID
	}

	catChanged := tx.CategoryID == nil || *tx.CategoryID != req.CategoryID
	if err := s.txRepo.UpdateFields(ctx, txID, fields); err != nil {
		return err
	}
	if req.Type == model.TypeExpense && catChanged && s.merchantRules != nil {
		merchant := textutil.ExtractMerchantFromNote(req.Note)
		if merchant == "" {
			merchant = textutil.ExtractMerchantFromNote(tx.Note)
		}
		if merchant != "" {
			s.merchantRules.LearnBestEffort(ctx, userID, merchant, req.CategoryID)
		}
	}
	if s.searchSvc != nil {
		if loaded, err := s.txRepo.FindByID(ctx, txID); err == nil {
			s.searchSvc.IndexTransactionAsync(loaded)
		}
	}
	return nil
}

// checkMoveTarget allows moving a transaction only to one of the user's open ledgers.
func (s *TransactionService) checkMoveTarget(ctx context.Context, userID, ledgerID uuid.UUID) error {
	if s.ledgerFinder == nil {
		return ErrLedgerUnavailable
	}
	ledger, err := s.ledgerFinder.FindOwned(ctx, userID, ledgerID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrLedgerUnavailable
	}
	if err != nil {
		return err
	}
	if ledger.Archived {
		return ErrLedgerUnavailable
	}
	return nil
}

// DeleteOwned moves a transaction to Trash.
func (s *TransactionService) DeleteOwned(ctx context.Context, userID, txID uuid.UUID) error {
	tx, err := s.txRepo.FindByID(ctx, txID)
	if err != nil {
		return err
	}
	if tx.UserID != userID {
		return ErrForbidden
	}
	if _, err = s.txRepo.DeleteByID(ctx, txID); err != nil {
		return err
	}
	if s.searchSvc != nil {
		s.searchSvc.DeleteTransactionAsync(txID)
	}
	return nil
}

// BulkDelete moves the selected transactions to Trash, with the chosen IOUs that were split from
// them, and returns how many transactions were moved.
func (s *TransactionService) BulkDelete(ctx context.Context, userID uuid.UUID, req dto.BulkDeleteRequest) (int64, error) {
	bulkRepo, ok := s.txRepo.(bulkTxRepository)
	if !ok {
		return 0, errors.New("bulk delete unsupported")
	}
	deletedIDs, err := bulkRepo.BulkDeleteByUserAndIDs(ctx, userID, req.IDs, req.DebtIDs)
	if err != nil {
		return 0, err
	}
	if s.searchSvc != nil {
		for _, id := range deletedIDs {
			s.searchSvc.DeleteTransactionAsync(id)
		}
	}
	return int64(len(deletedIDs)), nil
}

// Search finds a user's completed transactions and marks the ones with a photo.
func (s *TransactionService) Search(
	ctx context.Context,
	userID uuid.UUID,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
	limit int,
) (*dto.SearchTransactionsResponse, error) {
	resp, err := s.search(ctx, userID, query, txType, categoryID, limit)
	if err != nil {
		return nil, err
	}
	withPhotos := s.photoLookup(ctx, userID)
	for i := range resp.Items {
		resp.Items[i].HasPhoto = withPhotos[resp.Items[i].ID]
	}
	return resp, nil
}

// search searches a user's completed transactions via Meilisearch when configured or PostgreSQL otherwise.
func (s *TransactionService) search(
	ctx context.Context,
	userID uuid.UUID,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
	limit int,
) (*dto.SearchTransactionsResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s.searchSvc != nil {
		return s.searchSvc.Search(ctx, user, query, txType, categoryID, limit)
	}

	limit = normalizeSearchLimit(limit)
	trimmedQuery := strings.TrimSpace(query)
	txs, err := s.txRepo.SearchCompleted(ctx, user.ID, user.LedgerID(), trimmedQuery, txType, categoryID, limit)
	if err != nil {
		return nil, err
	}

	symbol := user.CurrencySymbol()
	decimals := user.CurrencyDecimals()
	items := make([]dto.TransactionItem, 0, len(txs))
	for _, tx := range txs {
		items = append(items, toTransactionItem(tx, symbol, decimals))
	}

	return &dto.SearchTransactionsResponse{
		Engine: "postgres",
		Query:  trimmedQuery,
		Total:  len(items),
		Items:  items,
	}, nil
}
