package service

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/wneessen/go-mail"
	"github.com/xuri/excelize/v2"
)

type ExportService struct {
	cfg      *config.Config
	txRepo   *repository.TransactionRepository
	userRepo *repository.UserRepository
	sem      chan struct{}
}

func NewExportService(cfg *config.Config, txRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *ExportService {
	return &ExportService{
		cfg:      cfg,
		txRepo:   txRepo,
		userRepo: userRepo,
		sem:      make(chan struct{}, 5),
	}
}

func (s *ExportService) BuildExcel(ctx context.Context, userID uint64, startDateStr, endDateStr string) (*bytes.Buffer, string, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}

	var startDate, endDate *time.Time
	if startDateStr != "" {
		t, err := time.Parse("2006-01-02", startDateStr)
		if err != nil {
			return nil, "", ErrInvalidDate
		}
		startDate = &t
	}
	if endDateStr != "" {
		t, err := time.Parse("2006-01-02", endDateStr)
		if err != nil {
			return nil, "", ErrInvalidDate
		}
		endDate = &t
	}

	transactions, err := s.txRepo.ListCompletedByDateRange(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, "", err
	}

	buf, err := buildExcelBuffer(user, transactions)
	if err != nil {
		return nil, "", fmt.Errorf("build excel: %w", err)
	}

	filename := fmt.Sprintf("transactions_%s.xlsx", user.Now().Format("2006-01-02"))
	return buf, filename, nil
}

func (s *ExportService) ExportAndEmail(ctx context.Context, userID uint64, req dto.ExportRequest) error {
	buf, _, err := s.BuildExcel(ctx, userID, req.StartDate, req.EndDate)
	if err != nil {
		return err
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	go func() {
		if s.sem != nil {
			s.sem <- struct{}{}
			defer func() { <-s.sem }()
		}

		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := s.sendEmailWithAttachment(bgCtx, user, req.Email, buf); err != nil {
			slog.Error("async export email failed", "user_id", userID, "email", req.Email, "error", err)
			return
		}
		slog.Info("async export email sent", "user_id", userID, "email", req.Email)
	}()

	return nil
}

func buildExcelBuffer(user *model.User, transactions []model.Transaction) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Transactions"
	_ = f.SetSheetName("Sheet1", sheet)

	headers := []string{"No.", "Date", "Category", "Note", "Income/Expense", "Currency", "Income", "Expense", "Account"}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}

	boldStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetRowStyle(sheet, 1, 1, boldStyle)

	var runningBalance float64
	currencyCode := user.CurrencyCode()

	for i, tx := range transactions {
		row := i + 2
		dateStr := ""
		if tx.Date != nil {
			dateStr = tx.Date.Format("2006-01-02")
		}
		catName := ""
		if tx.Category != nil {
			catName = tx.Category.Name
		}

		var incomeVal, expenseVal any
		if tx.Type == model.TypeIncome {
			runningBalance = round2(runningBalance + tx.Amount)
			incomeVal = round2(tx.Amount)
			expenseVal = ""
		} else {
			runningBalance = round2(runningBalance - tx.Amount)
			incomeVal = ""
			expenseVal = round2(tx.Amount)
		}

		values := []any{
			i + 1,
			dateStr,
			catName,
			tx.Note,
			tx.Type.Label(),
			currencyCode,
			incomeVal,
			expenseVal,
			round2(runningBalance),
		}
		for col, v := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

func (s *ExportService) sendEmailWithAttachment(ctx context.Context, user *model.User, toEmail string, xlsx *bytes.Buffer) error {
	m := mail.NewMsg()
	from := s.cfg.SMTPFrom
	if from == "" {
		from = s.cfg.SMTPUser
	}
	if err := m.From(from); err != nil {
		return err
	}
	if err := m.To(toEmail); err != nil {
		return err
	}
	m.Subject(fmt.Sprintf("Money Manager Export - %s", user.DisplayName))

	body := fmt.Sprintf(
		"Hi %s,\n\nThank you for using Money Manager. Your transaction log is attached as transaction.xlsx.\n",
		user.DisplayName,
	)
	m.SetBodyString(mail.TypeTextPlain, body)
	if err := m.AttachReader("transaction.xlsx", bytes.NewReader(xlsx.Bytes())); err != nil {
		return err
	}

	client, err := mail.NewClient(
		s.cfg.SMTPHost,
		mail.WithPort(s.cfg.SMTPPort),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(s.cfg.SMTPUser),
		mail.WithPassword(s.cfg.SMTPPassword),
		mail.WithTLSPortPolicy(mail.TLSOpportunistic),
	)
	if err != nil {
		return err
	}
	return client.DialAndSendWithContext(ctx, m)
}
