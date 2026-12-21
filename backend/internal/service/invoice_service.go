package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

var (
	ErrInvalidInvoicePeriod = errors.New("invalid start_month, must be one of 1, 3, 5, 7, 9, 11")
	ErrInvalidWinningNumber = errors.New("winning numbers must be 8-digit numeric strings")
	ErrCurrencyNotTWD       = errors.New("taiwan e-invoice lottery is only available for TWD currency")
)

const (
	prizeAmountSpecial = 10000000.0
	prizeAmountGrand   = 2000000.0
	prizeAmountFirst   = 200000.0
	prizeAmountSecond  = 40000.0
	prizeAmountThird   = 10000.0
	prizeAmountFourth  = 4000.0
	prizeAmountFifth   = 1000.0
	prizeAmountSixth   = 200.0
)

type invoiceTxRepository interface {
	ListInvoicesByDateRange(ctx context.Context, userID, ledgerID uuid.UUID, start, end time.Time) ([]model.Transaction, error)
}

type invoiceLedgerFinder interface {
	FindByCurrencyCode(ctx context.Context, userID uuid.UUID, code string, preferID uuid.UUID) (*model.Ledger, error)
}

type InvoiceDrawFinder interface {
	FindByPeriod(ctx context.Context, year, startMonth int) (*model.InvoiceDraw, error)
}

type InvoiceTransactionWriter interface {
	FindByUserAndInvoiceNumber(ctx context.Context, userID uuid.UUID, invoiceNumber string) (*model.Transaction, error)
	Create(ctx context.Context, tx *model.Transaction) error
}

type BatchInvoiceTransactionWriter interface {
	FindExistingInvoiceNumbers(ctx context.Context, userID uuid.UUID, invoiceNumbers []string) (map[string]struct{}, error)
	CreateBatch(ctx context.Context, items []model.Transaction) error
}

type InvoiceCategoryLister interface {
	ListCategoriesForUser(ctx context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error)
}

type InvoiceMerchantRuleLookup interface {
	ListLookups(ctx context.Context, userID uuid.UUID) ([]match.MerchantRuleLookup, error)
}

type InvoiceService struct {
	txRepo        invoiceTxRepository
	userRepo      userFinder
	drawFinder    InvoiceDrawFinder
	txWriter      InvoiceTransactionWriter
	catLister     InvoiceCategoryLister
	merchantRules InvoiceMerchantRuleLookup
	ledgerFinder  invoiceLedgerFinder
	searchSvc     *SearchService
}

func NewInvoiceService(txRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *InvoiceService {
	svc := &InvoiceService{}
	if txRepo != nil {
		svc.txRepo = txRepo
		svc.txWriter = txRepo
	}
	if userRepo != nil {
		svc.userRepo = userRepo
	}
	return svc
}

func (s *InvoiceService) SetDrawFinder(df InvoiceDrawFinder) {
	s.drawFinder = df
}

func (s *InvoiceService) SetTransactionWriter(w InvoiceTransactionWriter) {
	s.txWriter = w
}

func (s *InvoiceService) SetCategoryLister(l InvoiceCategoryLister) {
	s.catLister = l
}

func (s *InvoiceService) SetMerchantRuleService(mr InvoiceMerchantRuleLookup) {
	s.merchantRules = mr
}

func (s *InvoiceService) SetSearchService(searchSvc *SearchService) {
	s.searchSvc = searchSvc
}

// SetLedgerFinder lets invoices use the user's TWD ledger when another ledger is active.
func (s *InvoiceService) SetLedgerFinder(f invoiceLedgerFinder) {
	s.ledgerFinder = f
}

// invoiceLedger returns the ledger that holds the user's Taiwan e-invoices. Invoices are
// always in NT$, so this is the active ledger when it is in TWD, otherwise the user's
// first TWD ledger. It returns ErrCurrencyNotTWD when the user has no TWD ledger.
func (s *InvoiceService) invoiceLedger(ctx context.Context, user *model.User) (*model.Ledger, error) {
	if user.CurrencyCode() == "TWD" {
		if user.ActiveLedger != nil {
			return user.ActiveLedger, nil
		}
		return &model.Ledger{ID: user.LedgerID(), UserID: user.ID, Currency: user.Currency}, nil
	}
	if s.ledgerFinder == nil {
		return nil, ErrCurrencyNotTWD
	}
	ledger, err := s.ledgerFinder.FindByCurrencyCode(ctx, user.ID, "TWD", user.LedgerID())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCurrencyNotTWD
	}
	return ledger, err
}

// invoiceCurrency returns the display symbol and decimals of an invoice ledger.
func invoiceCurrency(ledger *model.Ledger) (string, int) {
	if ledger != nil && ledger.Currency != nil && ledger.Currency.Symbol != "" {
		return ledger.Currency.Symbol, ledger.ShownDecimals()
	}
	return "NT$", 0
}

func newInvoiceServiceWithDeps(txRepo invoiceTxRepository, userRepo userFinder) *InvoiceService {
	svc := &InvoiceService{
		txRepo:   txRepo,
		userRepo: userRepo,
	}
	if w, ok := txRepo.(InvoiceTransactionWriter); ok {
		svc.txWriter = w
	}
	return svc
}

func (s *InvoiceService) ListByPeriod(ctx context.Context, userID uuid.UUID, year, startMonth int) (*dto.InvoiceListResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ledger, err := s.invoiceLedger(ctx, user)
	if err != nil {
		return nil, err
	}

	resolvedYear, resolvedStart, resolvedEnd, startDate, endDate, err := resolveBiMonthlyPeriod(user.Now(), year, startMonth)
	if err != nil {
		return nil, err
	}

	txs, err := s.txRepo.ListInvoicesByDateRange(ctx, userID, ledger.ID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	invoices := make([]dto.InvoiceItem, 0, len(txs))
	for _, tx := range txs {
		invNum := ""
		if tx.InvoiceNumber != nil {
			invNum = *tx.InvoiceNumber
		}
		dateStr := ""
		if tx.Date != nil {
			dateStr = tx.Date.Format("2006-01-02")
		}
		catName := ""
		if tx.Category != nil {
			catName = tx.Category.Name
		}
		invoices = append(invoices, dto.InvoiceItem{
			ID:            tx.ID,
			InvoiceNumber: invNum,
			Date:          dateStr,
			Amount:        round2(tx.Amount),
			Note:          tx.Note,
			CategoryName:  catName,
		})
	}

	symbol, decimals := invoiceCurrency(ledger)
	return &dto.InvoiceListResponse{
		Year:             resolvedYear,
		StartMonth:       resolvedStart,
		EndMonth:         resolvedEnd,
		CurrencySymbol:   symbol,
		CurrencyDecimals: decimals,
		Invoices:         invoices,
	}, nil
}

func (s *InvoiceService) CheckLottery(ctx context.Context, userID uuid.UUID, req dto.CheckLotteryRequest) (*dto.CheckLotteryResponse, error) {
	special := strings.TrimSpace(req.SpecialPrize)
	if special != "" && !isEightDigits(special) {
		return nil, ErrInvalidWinningNumber
	}
	grand := strings.TrimSpace(req.GrandPrize)
	if grand != "" && !isEightDigits(grand) {
		return nil, ErrInvalidWinningNumber
	}

	firstPrizes := make([]string, 0, len(req.FirstPrizes))
	for _, raw := range req.FirstPrizes {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if !isEightDigits(trimmed) {
			return nil, ErrInvalidWinningNumber
		}
		firstPrizes = append(firstPrizes, trimmed)
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ledger, err := s.invoiceLedger(ctx, user)
	if err != nil {
		return nil, err
	}

	resolvedYear, resolvedStart, resolvedEnd, startDate, endDate, err := resolveBiMonthlyPeriod(user.Now(), req.Year, req.StartMonth)
	if err != nil {
		return nil, err
	}

	txs, err := s.txRepo.ListInvoicesByDateRange(ctx, userID, ledger.ID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	results := make([]dto.InvoicePrizeResult, 0, len(txs))
	winners := make([]dto.InvoicePrizeResult, 0)
	var totalPrize float64

	for _, tx := range txs {
		invNum := ""
		if tx.InvoiceNumber != nil {
			invNum = *tx.InvoiceNumber
		}
		dateStr := ""
		if tx.Date != nil {
			dateStr = tx.Date.Format("2006-01-02")
		}

		digits := extractInvoiceDigits(invNum)
		tier, prize := matchTaiwanInvoicePrize(digits, special, grand, firstPrizes)

		res := dto.InvoicePrizeResult{
			ID:            tx.ID,
			InvoiceNumber: invNum,
			Date:          dateStr,
			Amount:        round2(tx.Amount),
			Note:          tx.Note,
			PrizeTier:     tier,
			PrizeAmount:   prize,
		}
		results = append(results, res)
		if prize > 0 {
			winners = append(winners, res)
			totalPrize += prize
		}
	}

	return &dto.CheckLotteryResponse{
		Year:         resolvedYear,
		StartMonth:   resolvedStart,
		EndMonth:     resolvedEnd,
		TotalChecked: len(results),
		TotalPrize:   round2(totalPrize),
		Winners:      winners,
		Results:      results,
	}, nil
}

// GetDraw returns the synced official Taiwan e-invoice winning numbers for the given bi-monthly period.
func (s *InvoiceService) GetDraw(ctx context.Context, userID uuid.UUID, year, startMonth int) (*dto.InvoiceDrawResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := s.invoiceLedger(ctx, user); err != nil {
		return nil, err
	}

	resolvedYear, resolvedStart, _, _, _, err := resolveBiMonthlyPeriod(user.Now(), year, startMonth)
	if err != nil {
		return nil, err
	}

	if s.drawFinder == nil {
		return &dto.InvoiceDrawResponse{Draw: nil}, nil
	}

	draw, err := s.drawFinder.FindByPeriod(ctx, resolvedYear, resolvedStart)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &dto.InvoiceDrawResponse{Draw: nil}, nil
		}
		return nil, err
	}
	if draw == nil {
		return &dto.InvoiceDrawResponse{Draw: nil}, nil
	}

	var firstPrizes []string
	if len(draw.FirstPrizes) > 0 {
		if err := json.Unmarshal(draw.FirstPrizes, &firstPrizes); err != nil {
			return nil, err
		}
	}
	if firstPrizes == nil {
		firstPrizes = []string{}
	}

	drawYear := draw.Year
	if drawYear == 0 {
		drawYear = resolvedYear
	}
	drawStartMonth := int(draw.StartMonth)
	if drawStartMonth == 0 {
		drawStartMonth = resolvedStart
	}

	return &dto.InvoiceDrawResponse{
		Draw: &dto.InvoiceDrawDTO{
			Year:         drawYear,
			StartMonth:   drawStartMonth,
			EndMonth:     drawStartMonth + 1,
			SpecialPrize: draw.SpecialPrize,
			GrandPrize:   draw.GrandPrize,
			FirstPrizes:  firstPrizes,
			PublishedAt:  draw.PublishedAt,
		},
	}, nil
}

// ImportCarrierCSV parses a Taiwan e-invoice carrier CSV, deduplicates against the file and DB,
// matches expense categories, creates expense transactions, and indexes them for search.
func (s *InvoiceService) ImportCarrierCSV(ctx context.Context, userID uuid.UUID, rawCSV []byte) (*dto.ImportInvoicesResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ledger, err := s.invoiceLedger(ctx, user)
	if err != nil {
		return nil, err
	}

	writer := s.resolveTransactionWriter()
	if writer == nil {
		return nil, errors.New("invoice transaction writer is not configured")
	}

	parsed, skippedInvalid, err := ParseTaiwanCarrierCSV(rawCSV)
	if err != nil {
		return nil, err
	}

	var expenseCats []model.Category
	if s.catLister != nil {
		expType := model.TypeExpense
		cats, err := s.catLister.ListCategoriesForUser(ctx, userID, &expType)
		if err != nil {
			return nil, err
		}
		expenseCats = cats
	}

	var rules []match.MerchantRuleLookup
	if s.merchantRules != nil {
		if loadedRules, ruleErr := s.merchantRules.ListLookups(ctx, userID); ruleErr == nil {
			rules = loadedRules
		}
	}

	resp := &dto.ImportInvoicesResponse{
		SkippedInvalid: skippedInvalid,
		TotalRows:      len(parsed) + skippedInvalid,
	}
	seenInFile := make(map[string]struct{}, len(parsed))
	unique := make([]ParsedCarrierInvoice, 0, len(parsed))
	for _, inv := range parsed {
		if _, dup := seenInFile[inv.InvoiceNumber]; dup {
			resp.SkippedDuplicates++
			continue
		}
		seenInFile[inv.InvoiceNumber] = struct{}{}
		unique = append(unique, inv)
	}

	if batchWriter, ok := writer.(BatchInvoiceTransactionWriter); ok {
		invNums := make([]string, 0, len(unique))
		for _, inv := range unique {
			invNums = append(invNums, inv.InvoiceNumber)
		}
		existing, err := batchWriter.FindExistingInvoiceNumbers(ctx, userID, invNums)
		if err != nil {
			return nil, err
		}

		toCreate := make([]model.Transaction, 0, len(unique))
		for _, inv := range unique {
			if _, dup := existing[inv.InvoiceNumber]; dup {
				resp.SkippedDuplicates++
				continue
			}
			toCreate = append(toCreate, buildCarrierInvoiceTransaction(userID, ledger.ID, inv, expenseCats, rules))
		}
		if len(toCreate) > 0 {
			if err := batchWriter.CreateBatch(ctx, toCreate); err != nil {
				return nil, err
			}
			if s.searchSvc != nil {
				s.searchSvc.IndexBatchAsync(toCreate)
			}
			resp.Imported = len(toCreate)
		}
		return resp, nil
	}

	for _, inv := range unique {
		existing, err := writer.FindByUserAndInvoiceNumber(ctx, userID, inv.InvoiceNumber)
		if err == nil && existing != nil {
			resp.SkippedDuplicates++
			continue
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}

		tx := buildCarrierInvoiceTransaction(userID, ledger.ID, inv, expenseCats, rules)
		if err := writer.Create(ctx, &tx); err != nil {
			return nil, err
		}
		if s.searchSvc != nil {
			s.searchSvc.IndexTransactionAsync(&tx)
		}
		resp.Imported++
	}

	return resp, nil
}

func buildCarrierInvoiceTransaction(userID, ledgerID uuid.UUID, inv ParsedCarrierInvoice, expenseCats []model.Category, rules []match.MerchantRuleLookup) model.Transaction {
	matchedCat := match.MatchExpenseCategoryWithRules(match.ExpenseCategorizeInput{
		Merchant: inv.StoreName,
		Items:    inv.Items,
	}, expenseCats, rules)
	var catID *uuid.UUID
	if matchedCat != nil {
		id := matchedCat.ID
		catID = &id
	}
	invNum := inv.InvoiceNumber
	txDate := inv.Date
	return model.Transaction{
		UserID:        userID,
		LedgerID:      ledgerID,
		Type:          model.TypeExpense,
		CategoryID:    catID,
		Category:      matchedCat,
		Amount:        round2(inv.Amount),
		Date:          &txDate,
		Note:          buildCarrierInvoiceNote(inv),
		InvoiceNumber: &invNum,
		Step:          model.StepCompleteQuick,
	}
}

func (s *InvoiceService) resolveTransactionWriter() InvoiceTransactionWriter {
	if s.txWriter != nil {
		return s.txWriter
	}
	if w, ok := s.txRepo.(InvoiceTransactionWriter); ok {
		return w
	}
	return nil
}

func matchInvoiceExpenseCategory(storeName string, items []string, categories []model.Category) *model.Category {
	if len(categories) == 0 {
		return nil
	}

	candidates := make([]string, 0, 1+len(items))
	if s := strings.TrimSpace(strings.ToLower(storeName)); s != "" {
		candidates = append(candidates, s)
	}
	for _, item := range items {
		if clean := strings.TrimSpace(strings.ToLower(item)); clean != "" {
			candidates = append(candidates, clean)
		}
	}

	bestScore := 0
	var bestCat *model.Category

	if len(candidates) > 0 {
		for i := range categories {
			cat := &categories[i]
			if cat.Type != model.TypeExpense {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(cat.Name), "other expense") {
				continue
			}

			targets := match.CategoryTargets(cat)
			customBonus := 0
			if cat.UserID != nil {
				customBonus = 5
			}

			for _, cand := range candidates {
				for _, target := range targets {
					score := match.ScoreKeyword(cand, target, false)
					if score > 0 {
						total := score + customBonus
						if total > bestScore {
							bestScore = total
							bestCat = cat
						}
					}
				}
			}
		}
	}

	if bestCat != nil {
		return bestCat
	}

	for i := range categories {
		cat := &categories[i]
		if cat.Type == model.TypeExpense && strings.EqualFold(strings.TrimSpace(cat.Name), "other expense") {
			return cat
		}
	}
	return nil
}

func buildCarrierInvoiceNote(inv ParsedCarrierInvoice) string {
	store := strings.TrimSpace(inv.StoreName)
	items := make([]string, 0, len(inv.Items))
	for _, item := range inv.Items {
		if clean := strings.TrimSpace(item); clean != "" {
			items = append(items, clean)
		}
	}

	var note string
	switch {
	case store != "" && len(items) > 0:
		note = store + " - " + strings.Join(items, ", ")
	case store != "":
		note = store
	case len(items) > 0:
		note = strings.Join(items, ", ")
	default:
		note = "Invoice " + inv.InvoiceNumber
	}

	return textutil.TruncateRunes(note, 500, true)
}

func resolveBiMonthlyPeriod(now time.Time, year, startMonth int) (int, int, int, time.Time, time.Time, error) {
	if year == 0 {
		year = now.Year()
	}
	if startMonth == 0 {
		startMonth = ((int(now.Month())-1)/2)*2 + 1
	}

	switch startMonth {
	case 1, 3, 5, 7, 9, 11:
	default:
		return 0, 0, 0, time.Time{}, time.Time{}, ErrInvalidInvoicePeriod
	}

	endMonth := startMonth + 1
	startDate := time.Date(year, time.Month(startMonth), 1, 0, 0, 0, 0, time.UTC)
	endDate := startDate.AddDate(0, 2, 0)
	return year, startMonth, endMonth, startDate, endDate, nil
}

func matchTaiwanInvoicePrize(digits, special, grand string, firstPrizes []string) (string, float64) {
	if len(digits) != 8 {
		return "", 0
	}

	bestTier := ""
	bestAmount := 0.0
	consider := func(tier string, amount float64) {
		if amount > bestAmount {
			bestTier = tier
			bestAmount = amount
		}
	}

	if special != "" && digits == special {
		consider("special_prize", prizeAmountSpecial)
	}
	if grand != "" && digits == grand {
		consider("grand_prize", prizeAmountGrand)
	}

	type suffixTier struct {
		length int
		tier   string
		amount float64
	}
	tiers := []suffixTier{
		{8, "first", prizeAmountFirst},
		{7, "second", prizeAmountSecond},
		{6, "third", prizeAmountThird},
		{5, "fourth", prizeAmountFourth},
		{4, "fifth", prizeAmountFifth},
		{3, "sixth", prizeAmountSixth},
	}

	for _, fp := range firstPrizes {
		for _, t := range tiers {
			offset := 8 - t.length
			if digits[offset:] == fp[offset:] {
				consider(t.tier, t.amount)
				break
			}
		}
	}

	return bestTier, bestAmount
}

func extractInvoiceDigits(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] >= '0' && raw[i] <= '9' {
			b.WriteByte(raw[i])
		}
	}
	digits := b.String()
	if len(digits) < 8 {
		return ""
	}
	return digits[len(digits)-8:]
}

func isEightDigits(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < 8; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
