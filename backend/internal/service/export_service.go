package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/money"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/safe"
	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
	"github.com/wneessen/go-mail"
	"github.com/xuri/excelize/v2"
)

const (
	MaxExportRows = 50000
	// exportNotePage is how many notes are read from the database at a time.
	exportNotePage = 500
)

var ErrInvalidExportFormat = errors.New("invalid format, must be xlsx, csv, or pdf")

// noteExportSource lists a user's notes by view. repository.NoteRepository implements it.
type noteExportSource interface {
	List(ctx context.Context, userID uuid.UUID, view, q, tag string, offset, limit int) ([]model.Note, error)
}

type ExportService struct {
	cfg      *config.Config
	txRepo   *repository.TransactionRepository
	userRepo *repository.UserRepository
	noteRepo noteExportSource
	sem      chan struct{}
	wg       sync.WaitGroup
}

func NewExportService(cfg *config.Config, txRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *ExportService {
	return &ExportService{
		cfg:      cfg,
		txRepo:   txRepo,
		userRepo: userRepo,
		sem:      make(chan struct{}, 5),
	}
}

// SetNoteRepository adds a Notes sheet to the Excel export. Without it the export is
// transactions only.
func (s *ExportService) SetNoteRepository(r noteExportSource) {
	s.noteRepo = r
}

func (s *ExportService) Wait() {
	if s == nil {
		return
	}
	s.wg.Wait()
}

func (s *ExportService) loadExportData(ctx context.Context, userID uuid.UUID, startDateStr, endDateStr, tag string) (*model.User, []model.Transaction, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	var startDate, endDate *time.Time
	if startDateStr != "" {
		t, err := time.Parse("2006-01-02", startDateStr)
		if err != nil {
			return nil, nil, ErrInvalidDate
		}
		startDate = &t
	}
	if endDateStr != "" {
		t, err := time.Parse("2006-01-02", endDateStr)
		if err != nil {
			return nil, nil, ErrInvalidDate
		}
		endDate = &t
	}

	transactions, err := s.txRepo.ListCompletedByDateRangeAndTag(ctx, userID, user.LedgerID(), startDate, endDate, tag, MaxExportRows)
	if err != nil {
		return nil, nil, err
	}
	return user, transactions, nil
}

func (s *ExportService) BuildExcel(ctx context.Context, userID uuid.UUID, startDateStr, endDateStr string, tag ...string) (*bytes.Buffer, string, error) {
	var tagFilter string
	if len(tag) > 0 {
		tagFilter = tag[0]
	}
	user, transactions, err := s.loadExportData(ctx, userID, startDateStr, endDateStr, tagFilter)
	if err != nil {
		return nil, "", err
	}
	notes, err := s.loadExportNotes(ctx, userID, tagFilter)
	if err != nil {
		return nil, "", err
	}

	buf, err := buildExcelBuffer(user, transactions, notes)
	if err != nil {
		return nil, "", fmt.Errorf("build excel: %w", err)
	}

	filename := fmt.Sprintf("transactions_%s.xlsx", user.Now().Format("2006-01-02"))
	return buf, filename, nil
}

// SanitizeCSVCell neutralizes spreadsheet formula injection by prefixing dangerous leading characters with a single quote.
func SanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	trimmed := strings.TrimLeft(s, " \t\r\n")
	var trimmedFirst byte
	if len(trimmed) > 0 {
		trimmedFirst = trimmed[0]
	}
	if isCSVFormulaPrefix(s[0]) || isCSVFormulaPrefix(trimmedFirst) {
		return "'" + s
	}
	return s
}

func isCSVFormulaPrefix(b byte) bool {
	switch b {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	default:
		return false
	}
}

// BuildCSV builds a formula-safe CSV statement for the user's completed transactions.
func (s *ExportService) BuildCSV(ctx context.Context, userID uuid.UUID, startDateStr, endDateStr string, tag ...string) (*bytes.Buffer, string, error) {
	var tagFilter string
	if len(tag) > 0 {
		tagFilter = tag[0]
	}
	user, transactions, err := s.loadExportData(ctx, userID, startDateStr, endDateStr, tagFilter)
	if err != nil {
		return nil, "", err
	}

	buf, err := buildCSVBuffer(user, transactions)
	if err != nil {
		return nil, "", fmt.Errorf("build csv: %w", err)
	}

	filename := fmt.Sprintf("transactions_%s.csv", user.Now().Format("2006-01-02"))
	return buf, filename, nil
}

// BuildPDF builds a paginated PDF 1.4 statement for the user's completed transactions.
func (s *ExportService) BuildPDF(ctx context.Context, userID uuid.UUID, startDateStr, endDateStr string, tag ...string) (*bytes.Buffer, string, error) {
	var tagFilter string
	if len(tag) > 0 {
		tagFilter = tag[0]
	}
	user, transactions, err := s.loadExportData(ctx, userID, startDateStr, endDateStr, tagFilter)
	if err != nil {
		return nil, "", err
	}

	buf, err := buildPDFBuffer(user, transactions, startDateStr, endDateStr, tagFilter)
	if err != nil {
		return nil, "", fmt.Errorf("build pdf: %w", err)
	}

	filename := fmt.Sprintf("transactions_%s.pdf", user.Now().Format("2006-01-02"))
	return buf, filename, nil
}

func (s *ExportService) ExportAndEmail(ctx context.Context, userID uuid.UUID, req dto.ExportRequest) error {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" {
		format = "xlsx"
	}

	var (
		buf      *bytes.Buffer
		filename string
		mimeType string
		err      error
	)
	switch format {
	case "xlsx":
		buf, filename, err = s.BuildExcel(ctx, userID, req.StartDate, req.EndDate, req.Tag)
		mimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "csv":
		buf, filename, err = s.BuildCSV(ctx, userID, req.StartDate, req.EndDate, req.Tag)
		mimeType = "text/csv; charset=utf-8"
	case "pdf":
		buf, filename, err = s.BuildPDF(ctx, userID, req.StartDate, req.EndDate, req.Tag)
		mimeType = "application/pdf"
	default:
		return ErrInvalidExportFormat
	}
	if err != nil {
		return err
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		// Registered after wg.Done, so it runs before it and still lets the goroutine finish.
		defer safe.Recover("async export email")
		if s.sem != nil {
			s.sem <- struct{}{}
			defer func() { <-s.sem }()
		}

		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		masked := textutil.MaskEmail(req.Email)
		if err := s.sendEmailWithAttachment(bgCtx, req.Email, buf, filename, mimeType); err != nil {
			// The SMTP error may echo the recipient address, so mask it there too.
			slog.Error("async export email failed", "user_id", userID, "email", masked, "error", maskAddressIn(err.Error(), req.Email, masked))
			return
		}
		slog.Info("async export email sent", "user_id", userID, "email", masked)
	}()

	return nil
}

// loadExportNotes returns the user's active and archived notes, never Trash, with the
// tag filter applied when one is given. Notes have no date, so the date range does not apply.
func (s *ExportService) loadExportNotes(ctx context.Context, userID uuid.UUID, tag string) ([]model.Note, error) {
	if s.noteRepo == nil {
		return nil, nil
	}
	var notes []model.Note
	for _, view := range []string{model.NoteViewActive, model.NoteViewArchived} {
		for offset := 0; len(notes) < MaxExportRows; offset += exportNotePage {
			page, err := s.noteRepo.List(ctx, userID, view, "", tag, offset, exportNotePage)
			if err != nil {
				return nil, err
			}
			notes = append(notes, page...)
			if len(page) < exportNotePage {
				break
			}
		}
	}
	if len(notes) > MaxExportRows {
		notes = notes[:MaxExportRows]
	}
	return notes, nil
}

// addNotesSheet writes the Notes sheet. Dates are shown in the user's timezone.
func addNotesSheet(f *excelize.File, user *model.User, notes []model.Note, boldStyle int) error {
	const sheet = "Notes"
	if _, err := f.NewSheet(sheet); err != nil {
		return err
	}
	headers := []string{"No.", "Created", "Status", "Pinned", "Tags", "Note"}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = f.SetCellStr(sheet, cell, h)
	}
	_ = f.SetRowStyle(sheet, 1, 1, boldStyle)

	loc := user.Location()
	for i, n := range notes {
		row := i + 2
		status := "Active"
		if n.ArchivedAt != nil {
			status = "Archived"
		}
		pinned := ""
		if n.Pinned {
			pinned = "Yes"
		}
		values := []any{
			i + 1,
			n.CreatedAt.In(loc).Format("2006-01-02 15:04"),
			status,
			pinned,
			SanitizeCSVCell(formatExportTags(n.TagList())),
			SanitizeCSVCell(n.Body),
		}
		for col, v := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			if strVal, ok := v.(string); ok {
				_ = f.SetCellStr(sheet, cell, strVal)
			} else {
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
	}
	return nil
}

func buildExcelBuffer(user *model.User, transactions []model.Transaction, notes []model.Note) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Transactions"
	_ = f.SetSheetName("Sheet1", sheet)

	headers := []string{"No.", "Date", "Category", "Note", "Income/Expense", "Currency", "Income", "Expense", "Account", "Tags"}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = f.SetCellStr(sheet, cell, h)
	}

	boldStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetRowStyle(sheet, 1, 1, boldStyle)

	var runningBalance money.Cents
	currencyCode := user.CurrencyCode()

	for i, tx := range transactions {
		row := i + 2
		dateStr, catName := txDateAndCategory(tx)
		amt := money.FromFloat(tx.Amount)

		var incomeVal, expenseVal any
		if tx.Type == model.TypeIncome {
			runningBalance += amt
			incomeVal = amt.Float64()
			expenseVal = ""
		} else {
			runningBalance -= amt
			incomeVal = ""
			expenseVal = amt.Float64()
		}

		values := []any{
			i + 1,
			dateStr,
			SanitizeCSVCell(catName),
			SanitizeCSVCell(tx.Note),
			tx.Type.Label(),
			currencyCode,
			incomeVal,
			expenseVal,
			runningBalance.Float64(),
			SanitizeCSVCell(formatExportTags(tx.TagList())),
		}
		for col, v := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			if strVal, ok := v.(string); ok {
				_ = f.SetCellStr(sheet, cell, strVal)
			} else {
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
	}

	if len(notes) > 0 {
		if err := addNotesSheet(f, user, notes, boldStyle); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

func formatExportAmount(v float64, decimals int) string {
	if decimals < 0 {
		decimals = 2
	}
	return strconv.FormatFloat(round2(v), 'f', decimals, 64)
}

func txDateAndCategory(tx model.Transaction) (string, string) {
	dateStr := ""
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006-01-02")
	}
	catName := ""
	if tx.Category != nil {
		catName = tx.Category.Name
	}
	return dateStr, catName
}

func formatExportTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	prefixed := make([]string, 0, len(tags))
	for _, t := range tags {
		prefixed = append(prefixed, "#"+t)
	}
	return strings.Join(prefixed, ", ")
}

func buildCSVBuffer(user *model.User, transactions []model.Transaction) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	headers := []string{"No.", "Date", "Category", "Note", "Income/Expense", "Currency", "Income", "Expense", "Account", "Tags"}
	if err := w.Write(headers); err != nil {
		return nil, err
	}

	var runningBalance money.Cents
	currencyCode := user.CurrencyCode()
	decimals := user.CurrencyDecimals()

	for i, tx := range transactions {
		dateStr, catName := txDateAndCategory(tx)
		amt := money.FromFloat(tx.Amount)
		var incomeStr, expenseStr string
		if tx.Type == model.TypeIncome {
			runningBalance += amt
			incomeStr = formatExportAmount(amt.Float64(), decimals)
		} else {
			runningBalance -= amt
			expenseStr = formatExportAmount(amt.Float64(), decimals)
		}

		record := []string{
			strconv.Itoa(i + 1),
			dateStr,
			SanitizeCSVCell(catName),
			SanitizeCSVCell(tx.Note),
			tx.Type.Label(),
			currencyCode,
			incomeStr,
			expenseStr,
			formatExportAmount(runningBalance.Float64(), decimals),
			SanitizeCSVCell(formatExportTags(tx.TagList())),
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return &buf, nil
}

func buildPDFBuffer(user *model.User, transactions []model.Transaction, startDateStr, endDateStr string, tag ...string) (*bytes.Buffer, error) {
	currencyCode := user.CurrencyCode()
	decimals := user.CurrencyDecimals()

	period := "All dates"
	switch {
	case startDateStr != "" && endDateStr != "":
		period = fmt.Sprintf("%s to %s", startDateStr, endDateStr)
	case startDateStr != "":
		period = fmt.Sprintf("From %s", startDateStr)
	case endDateStr != "":
		period = fmt.Sprintf("Up to %s", endDateStr)
	}

	accountName := user.DisplayName
	if accountName == "" {
		accountName = user.LineUserID
	}

	title := "Money Manager Statement"
	subtitle := fmt.Sprintf("Account: %s | Period: %s | Currency: %s", accountName, period, currencyCode)
	if len(tag) > 0 {
		if normTag := textutil.NormalizeTag(tag[0]); normTag != "" {
			subtitle += " | Tag: #" + normTag
		}
	}
	headers := []string{"No.", "Date", "Category", "Note", "Type", "Income", "Expense", "Balance"}

	var totalIncome, totalExpense, runningBalance money.Cents
	rows := make([][]string, 0, len(transactions))

	for i, tx := range transactions {
		dateStr, catName := txDateAndCategory(tx)
		amt := money.FromFloat(tx.Amount)
		var incomeStr, expenseStr string
		if tx.Type == model.TypeIncome {
			totalIncome += amt
			runningBalance += amt
			incomeStr = formatExportAmount(amt.Float64(), decimals)
		} else {
			totalExpense += amt
			runningBalance -= amt
			expenseStr = formatExportAmount(amt.Float64(), decimals)
		}

		rows = append(rows, []string{
			strconv.Itoa(i + 1),
			dateStr,
			catName,
			tx.Note,
			tx.Type.Label(),
			incomeStr,
			expenseStr,
			formatExportAmount(runningBalance.Float64(), decimals),
			SanitizeCSVCell(formatExportTags(tx.TagList())),
		})
	}

	netBalance := totalIncome - totalExpense
	summaryLines := []string{
		fmt.Sprintf("Transactions: %d", len(transactions)),
		fmt.Sprintf("Total Income: %s %s", currencyCode, formatExportAmount(totalIncome.Float64(), decimals)),
		fmt.Sprintf("Total Expense: %s %s", currencyCode, formatExportAmount(totalExpense.Float64(), decimals)),
		fmt.Sprintf("Net Balance: %s %s", currencyCode, formatExportAmount(netBalance.Float64(), decimals)),
	}

	return GenerateStatementPDF(title, subtitle, headers, rows, summaryLines)
}

// maskAddressIn replaces the raw address inside text with its masked form. An empty address is
// left alone, because strings.ReplaceAll with an empty old string would insert text everywhere.
func maskAddressIn(text, address, masked string) string {
	if address == "" {
		return text
	}
	return strings.ReplaceAll(text, address, masked)
}

// sendEmailWithAttachment sends the export as a fixed message. The subject and body never contain
// user-controlled text, because anyone can register and send to any address from the app's mailer.
func (s *ExportService) sendEmailWithAttachment(ctx context.Context, toEmail string, attachment *bytes.Buffer, filename, mimeType string) error {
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
	m.Subject("Money Manager Export")

	body := fmt.Sprintf(
		"Hello,\n\nYour Money Manager export is attached as %s.\n\nIf you did not request this email, you can ignore it.\n",
		filename,
	)
	m.SetBodyString(mail.TypeTextPlain, body)
	if err := m.AttachReader(filename, bytes.NewReader(attachment.Bytes()), mail.WithFileContentType(mail.ContentType(mimeType))); err != nil {
		return err
	}

	client, err := mail.NewClient(
		s.cfg.SMTPHost,
		mail.WithPort(s.cfg.SMTPPort),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(s.cfg.SMTPUser),
		mail.WithPassword(s.cfg.SMTPPassword),
		// Mandatory TLS so the mailbox password and the export are never sent in plain text.
		mail.WithTLSPortPolicy(mail.TLSMandatory),
	)
	if err != nil {
		return err
	}
	return client.DialAndSendWithContext(ctx, m)
}
