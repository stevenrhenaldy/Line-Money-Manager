package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type stubReceiptScanner struct {
	res           *receipt.ScanResult
	err           error
	gotAllowTWQR  bool
	gotCategories []string
}

func (s *stubReceiptScanner) ScanWithOptions(_ context.Context, _ []byte, categories []string, _ time.Time, allowTaiwanQR bool) (*receipt.ScanResult, error) {
	s.gotAllowTWQR = allowTaiwanQR
	s.gotCategories = categories
	if s.err != nil {
		return nil, s.err
	}
	return s.res, nil
}

type stubCatLister struct {
	cats []model.Category
}

func (s stubCatLister) ListCategoriesForUser(_ context.Context, _ uuid.UUID, _ *model.TransactionType) ([]model.Category, error) {
	return s.cats, nil
}

type receiptScanTxRepoStub struct {
	createdTx *model.Transaction
	existing  map[string]*model.Transaction
}

func (r *receiptScanTxRepoStub) Create(_ context.Context, tx *model.Transaction) error {
	r.createdTx = tx
	return nil
}

func (r *receiptScanTxRepoStub) FindByID(_ context.Context, _ uuid.UUID) (*model.Transaction, error) {
	return nil, gorm.ErrRecordNotFound
}

func (r *receiptScanTxRepoStub) ListCompletedByMonth(_ context.Context, _, _ uuid.UUID, _, _ int) ([]model.Transaction, error) {
	return nil, nil
}

func (r *receiptScanTxRepoStub) UpdateFields(_ context.Context, _ uuid.UUID, _ map[string]any) error {
	return nil
}

func (r *receiptScanTxRepoStub) DeleteByID(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}

func (r *receiptScanTxRepoStub) SearchCompleted(_ context.Context, _, _ uuid.UUID, _ string, _ *model.TransactionType, _ *uuid.UUID, _ int) ([]model.Transaction, error) {
	return nil, nil
}

func (r *receiptScanTxRepoStub) GetMonthlyAggregates(_ context.Context, _, _ uuid.UUID, _, _ time.Time) ([]repository.MonthlyAggregateRow, error) {
	return nil, nil
}

func (r *receiptScanTxRepoStub) GetCategoryExpenseAggregates(_ context.Context, _, _ uuid.UUID, _, _ time.Time) ([]repository.CategoryAggregateRow, error) {
	return nil, nil
}

func (r *receiptScanTxRepoStub) FindByUserAndInvoiceNumber(_ context.Context, _ uuid.UUID, invoiceNumber string) (*model.Transaction, error) {
	if tx, ok := r.existing[invoiceNumber]; ok {
		return tx, nil
	}
	return nil, gorm.ErrRecordNotFound
}

type receiptScanUserRepoStub struct {
	user *model.User
}

func (u receiptScanUserRepoStub) FindByID(_ context.Context, _ uuid.UUID) (*model.User, error) {
	return u.user, nil
}

func TestTransactionServiceScanReceipt(t *testing.T) {
	twdUser := &model.User{
		ID:       testutil.UUID(7),
		Currency: &model.Currency{Code: "TWD", Symbol: "NT$", Decimals: 0},
		Timezone: "Asia/Taipei",
	}
	cats := []model.Category{
		{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food", Aliases: datatypes.JSON(`["coffee","cafe"]`)},
		{ID: testutil.UUID(2), Type: model.TypeExpense, Name: "other expense"},
	}

	t.Run("returns ErrScannerUnavailable when scanner not configured", func(t *testing.T) {
		svc := &TransactionService{
			txRepo:   &receiptScanTxRepoStub{},
			userRepo: receiptScanUserRepoStub{user: twdUser},
		}
		_, err := svc.ScanReceipt(context.Background(), testutil.UUID(7), []byte("img"))
		if !errors.Is(err, receipt.ErrScannerUnavailable) {
			t.Fatalf("err = %v, want ErrScannerUnavailable", err)
		}
	})

	t.Run("QR scan detects duplicate invoice and enables Taiwan QR for TWD", func(t *testing.T) {
		dupDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		txRepo := &receiptScanTxRepoStub{
			existing: map[string]*model.Transaction{
				"AB12345678": {ID: testutil.UUID(99), Date: &dupDate},
			},
		}
		scanner := &stubReceiptScanner{
			res: &receipt.ScanResult{
				Source:        receipt.SourceTaiwanQR,
				Amount:        185,
				Date:          time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
				Note:          "Invoice AB12345678",
				InvoiceNumber: "ab12345678",
			},
		}
		svc := &TransactionService{
			txRepo:         txRepo,
			userRepo:       receiptScanUserRepoStub{user: twdUser},
			catLister:      stubCatLister{cats: cats},
			receiptScanner: scanner,
		}

		resp, err := svc.ScanReceipt(context.Background(), testutil.UUID(7), []byte("img"))
		if err != nil {
			t.Fatalf("ScanReceipt failed: %v", err)
		}
		if !scanner.gotAllowTWQR {
			t.Fatal("expected allowTaiwanQR=true for TWD user")
		}
		if resp.InvoiceNumber != "AB12345678" || resp.DuplicateOfDate != "2026-12-01" {
			t.Fatalf("unexpected invoice/duplicate response: %+v", resp)
		}
		if resp.CategoryID == nil || *resp.CategoryID != testutil.UUID(2) {
			t.Fatalf("expected fallback to 'other expense' (ID 2), got %v", resp.CategoryID)
		}
	})

	t.Run("OCR scan matches category and builds combined note", func(t *testing.T) {
		scanner := &stubReceiptScanner{
			res: &receipt.ScanResult{
				Source:            receipt.SourceGeminiOCR,
				Amount:            120.5,
				Date:              time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
				Merchant:          "Starbucks",
				Note:              "Iced Latte",
				SuggestedCategory: "coffee",
			},
		}
		usdUser := &model.User{
			ID:       testutil.UUID(8),
			Currency: &model.Currency{Code: "USD", Symbol: "$", Decimals: 2},
			Timezone: "UTC",
		}
		svc := &TransactionService{
			txRepo:         &receiptScanTxRepoStub{},
			userRepo:       receiptScanUserRepoStub{user: usdUser},
			catLister:      stubCatLister{cats: cats},
			receiptScanner: scanner,
		}

		resp, err := svc.ScanReceipt(context.Background(), testutil.UUID(8), []byte("img"))
		if err != nil {
			t.Fatalf("ScanReceipt failed: %v", err)
		}
		if scanner.gotAllowTWQR {
			t.Fatal("expected allowTaiwanQR=false for USD user")
		}
		if resp.CategoryID == nil || *resp.CategoryID != testutil.UUID(1) {
			t.Fatalf("expected matched category 'food' (ID 1), got %v", resp.CategoryID)
		}
		if resp.Note != "Starbucks - Iced Latte" {
			t.Fatalf("note = %q, want %q", resp.Note, "Starbucks - Iced Latte")
		}
	})

	t.Run("zero amount returns ErrNoReceiptDetected", func(t *testing.T) {
		svc := &TransactionService{
			txRepo:   &receiptScanTxRepoStub{},
			userRepo: receiptScanUserRepoStub{user: twdUser},
			receiptScanner: &stubReceiptScanner{
				res: &receipt.ScanResult{Source: receipt.SourceGeminiOCR, Amount: 0},
			},
		}
		_, err := svc.ScanReceipt(context.Background(), testutil.UUID(7), []byte("img"))
		if !errors.Is(err, receipt.ErrNoReceiptDetected) {
			t.Fatalf("err = %v, want ErrNoReceiptDetected", err)
		}
	})
}

func TestTransactionServiceCreate_PersistsInvoiceNumber(t *testing.T) {
	txRepo := &receiptScanTxRepoStub{}
	user := &model.User{ID: testutil.UUID(1), ActiveLedgerID: ptrUUID(testutil.UUID(42))}
	svc := &TransactionService{txRepo: txRepo, userRepo: &fakeUserRepo{user: user}}

	tx, err := svc.Create(context.Background(), testutil.UUID(1), dto.CreateTransactionRequest{
		Type:          model.TypeExpense,
		Date:          "2026-12-07",
		CategoryID:    testutil.UUID(1),
		Amount:        150,
		Note:          "7-Eleven",
		InvoiceNumber: " xy98765432 ",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if tx.InvoiceNumber == nil || *tx.InvoiceNumber != "XY98765432" {
		t.Fatalf("InvoiceNumber = %v, want XY98765432", tx.InvoiceNumber)
	}
	if tx.LedgerID != testutil.UUID(42) {
		t.Fatalf("LedgerID = %d, want the active ledger 42", tx.LedgerID)
	}
}
