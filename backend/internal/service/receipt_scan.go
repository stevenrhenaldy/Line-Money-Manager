package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

type receiptScanner interface {
	ScanWithOptions(ctx context.Context, imageBytes []byte, categories []string, now time.Time, allowTaiwanQR bool) (*receipt.ScanResult, error)
}

type userCategoryLister interface {
	ListCategoriesForUser(ctx context.Context, userID uuid.UUID, txType *model.TransactionType) ([]model.Category, error)
}

type invoiceDuplicateFinder interface {
	FindByUserAndInvoiceNumber(ctx context.Context, userID uuid.UUID, invoiceNumber string) (*model.Transaction, error)
}

type merchantRuleStore interface {
	ListLookups(ctx context.Context, userID uuid.UUID) ([]match.MerchantRuleLookup, error)
	LearnBestEffort(ctx context.Context, userID uuid.UUID, rawPattern string, categoryID uuid.UUID)
	Forget(ctx context.Context, userID uuid.UUID, rawPattern string) error
}

// ScanReceipt extracts expense details from an uploaded receipt image, matches an expense category,
// and checks for an existing transaction with the same Taiwan e-Invoice number without saving.
func (s *TransactionService) ScanReceipt(ctx context.Context, userID uuid.UUID, imageBytes []byte) (*dto.ReceiptScanResponse, error) {
	if s.receiptScanner == nil {
		return nil, receipt.ErrScannerUnavailable
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	expType := model.TypeExpense
	var expenseCats []model.Category
	if s.catLister != nil {
		expenseCats, err = s.catLister.ListCategoriesForUser(ctx, userID, &expType)
		if err != nil {
			return nil, err
		}
	}

	catNames := make([]string, 0, len(expenseCats))
	for _, c := range expenseCats {
		catNames = append(catNames, c.Name)
	}

	res, err := s.receiptScanner.ScanWithOptions(ctx, imageBytes, catNames, user.Now(), user.CurrencyCode() == "TWD")
	if err != nil {
		return nil, err
	}
	if res == nil || res.Amount <= 0 || math.IsNaN(res.Amount) || math.IsInf(res.Amount, 0) {
		return nil, receipt.ErrNoReceiptDetected
	}

	note := buildScannedReceiptNote(res.Merchant, res.Note)
	var rules []match.MerchantRuleLookup
	if s.merchantRules != nil {
		if loadedRules, ruleErr := s.merchantRules.ListLookups(ctx, userID); ruleErr == nil {
			rules = loadedRules
		}
	}
	items := res.Items
	if len(items) == 0 && strings.TrimSpace(res.Note) != "" {
		items = splitNoteItems(res.Note)
	}
	matchedCat := match.MatchExpenseCategoryWithRules(match.ExpenseCategorizeInput{
		SellerTaxID:       res.SellerTaxID,
		Merchant:          res.Merchant,
		Items:             items,
		SuggestedCategory: res.SuggestedCategory,
	}, expenseCats, rules)

	var catID *uuid.UUID
	catName := ""
	if matchedCat != nil {
		id := matchedCat.ID
		catID = &id
		catName = matchedCat.Name
	}

	txDate := user.Now()
	if !res.Date.IsZero() {
		txDate = res.Date
	}

	invNum := strings.ToUpper(strings.TrimSpace(res.InvoiceNumber))
	var dupDate string
	if invNum != "" {
		if finder, ok := s.txRepo.(invoiceDuplicateFinder); ok {
			existing, findErr := finder.FindByUserAndInvoiceNumber(ctx, userID, invNum)
			if findErr == nil && existing != nil {
				if existing.Date != nil {
					dupDate = existing.Date.Format("2006-01-02")
				} else {
					dupDate = existing.CreatedAt.Format("2006-01-02")
				}
			} else if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
				slog.Warn("duplicate invoice lookup failed", "user_id", userID, "invoice_number", invNum, "error", findErr)
			}
		}
	}

	return &dto.ReceiptScanResponse{
		Source:          res.Source,
		Amount:          money.Round2(res.Amount),
		Date:            txDate.Format("2006-01-02"),
		Note:            note,
		CategoryID:      catID,
		CategoryName:    catName,
		InvoiceNumber:   invNum,
		DuplicateOfDate: dupDate,
		Merchant:        strings.TrimSpace(res.Merchant),
		SellerTaxID:     strings.TrimSpace(res.SellerTaxID),
	}, nil
}

func splitNoteItems(note string) []string {
	parts := strings.Split(note, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if clean := strings.TrimSpace(p); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

func buildScannedReceiptNote(merchant, note string) string {
	m := strings.TrimSpace(merchant)
	n := strings.TrimSpace(note)

	var combined string
	switch {
	case m != "" && n != "":
		if strings.Contains(strings.ToLower(n), strings.ToLower(m)) {
			combined = n
		} else {
			combined = m + " - " + n
		}
	case m != "":
		combined = m
	case n != "":
		combined = n
	default:
		combined = "Receipt"
	}
	return textutil.TruncateRunes(combined, 500, true)
}

func matchReceiptCategory(categories []model.Category, suggested, merchant, note string) *model.Category {
	if len(categories) == 0 {
		return nil
	}

	keywords := buildReceiptKeywords(suggested, merchant, note)
	var bestCat *model.Category
	bestScore := 0

	for i := range categories {
		cat := &categories[i]
		targets := match.CategoryTargets(cat)
		for _, kw := range keywords {
			for _, target := range targets {
				if score := match.ScoreKeyword(kw, target, true); score > bestScore {
					bestScore = score
					bestCat = cat
				}
			}
		}
	}

	if bestCat != nil && bestScore >= 40 {
		return bestCat
	}

	for i := range categories {
		if strings.EqualFold(categories[i].Name, "other expense") {
			return &categories[i]
		}
	}
	return &categories[0]
}

func buildReceiptKeywords(suggested, merchant, note string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	add := func(raw string) {
		for _, tok := range strings.Fields(strings.TrimSpace(raw)) {
			tok = strings.Trim(tok, ",.;:!?\"'()[]{}")
			if tok == "" {
				continue
			}
			low := strings.ToLower(tok)
			if _, ok := seen[low]; ok {
				continue
			}
			seen[low] = struct{}{}
			out = append(out, tok)
		}
	}

	if s := strings.TrimSpace(suggested); s != "" {
		low := strings.ToLower(s)
		seen[low] = struct{}{}
		out = append(out, s)
		add(s)
	}
	add(merchant)
	add(note)
	return out
}
