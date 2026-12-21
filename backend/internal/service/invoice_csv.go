package service

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"golang.org/x/text/encoding/traditionalchinese"
)

const (
	MaxInvoiceCSVBytes = 2 * 1024 * 1024
	MaxInvoiceCSVRows  = 1000
)

var (
	ErrInvalidInvoiceCSV = errors.New("invalid Taiwan carrier CSV")
	twInvoiceNoRegex     = regexp.MustCompile(`^[A-Z]{2}[0-9]{8}$`)
)

// ParsedCarrierInvoice represents a normalized invoice row extracted from a Taiwan carrier CSV export.
type ParsedCarrierInvoice struct {
	InvoiceNumber string
	Date          time.Time
	Amount        float64
	StoreName     string
	Items         []string
}

// ParseTaiwanCarrierCSV parses a Taiwan Ministry of Finance carrier CSV export
// in either Format A (official pipe-delimited M|/D| rows) or Format B (standard CSV with header row).
// Returns parsed valid invoices, the count of skipped invalid rows, and any fatal format error.
func ParseTaiwanCarrierCSV(raw []byte) ([]ParsedCarrierInvoice, int, error) {
	text, err := decodeCarrierCSVBytes(raw)
	if err != nil {
		return nil, 0, err
	}

	firstLine := firstNonEmptyLine(text)
	if firstLine == "" {
		return nil, 0, fmt.Errorf("%w: empty file", ErrInvalidInvoiceCSV)
	}

	if strings.HasPrefix(firstLine, "M|") || strings.HasPrefix(firstLine, "D|") {
		return parseCarrierPipeFormat(text)
	}
	return parseCarrierCommaFormat(text)
}

func decodeCarrierCSVBytes(raw []byte) (string, error) {
	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(cleaned)) == 0 {
		return "", fmt.Errorf("%w: empty file", ErrInvalidInvoiceCSV)
	}

	if !utf8.Valid(cleaned) {
		decoded, err := traditionalchinese.Big5.NewDecoder().Bytes(cleaned)
		if err != nil {
			return "", fmt.Errorf("%w: decode Big5: %v", ErrInvalidInvoiceCSV, err)
		}
		cleaned = bytes.TrimPrefix(decoded, []byte{0xEF, 0xBB, 0xBF})
		if !utf8.Valid(cleaned) {
			return "", fmt.Errorf("%w: invalid text encoding", ErrInvalidInvoiceCSV)
		}
	}

	normalized := strings.ReplaceAll(string(cleaned), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if strings.TrimSpace(normalized) == "" {
		return "", fmt.Errorf("%w: empty file", ErrInvalidInvoiceCSV)
	}
	return normalized, nil
}

func firstNonEmptyLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseCarrierPipeFormat(text string) ([]ParsedCarrierInvoice, int, error) {
	lines := strings.Split(text, "\n")
	invoices := make([]ParsedCarrierInvoice, 0)
	itemsByInvoice := make(map[string][]string)

	mRowCount := 0
	skippedInvalid := 0

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "M|"):
			mRowCount++
			if mRowCount > MaxInvoiceCSVRows {
				return nil, 0, fmt.Errorf("%w: exceeds maximum of %d rows", ErrInvalidInvoiceCSV, MaxInvoiceCSVRows)
			}

			fields := strings.Split(line, "|")
			if len(fields) < 8 {
				skippedInvalid++
				continue
			}

			status := ""
			if len(fields) >= 9 {
				status = strings.TrimSpace(fields[8])
			}
			if isVoidedInvoiceStatus(status) {
				continue
			}

			invNo := normalizeInvoiceNumber(fields[6])
			invDate, okDate := parseCarrierDate(fields[3])
			amount, okAmt := parseCarrierAmount(fields[7])
			if !twInvoiceNoRegex.MatchString(invNo) || !okDate || !okAmt {
				skippedInvalid++
				continue
			}

			invoices = append(invoices, ParsedCarrierInvoice{
				InvoiceNumber: invNo,
				Date:          invDate,
				Amount:        amount,
				StoreName:     strings.TrimSpace(fields[5]),
			})

		case strings.HasPrefix(line, "D|"):
			fields := strings.SplitN(line, "|", 4)
			if len(fields) < 4 {
				continue
			}
			invNo := normalizeInvoiceNumber(fields[1])
			itemName := strings.TrimSpace(fields[3])
			if invNo != "" && itemName != "" {
				itemsByInvoice[invNo] = append(itemsByInvoice[invNo], itemName)
			}

		default:
			skippedInvalid++
		}
	}

	if mRowCount == 0 {
		return nil, 0, fmt.Errorf("%w: no invoice rows found", ErrInvalidInvoiceCSV)
	}

	for i := range invoices {
		if items, ok := itemsByInvoice[invoices[i].InvoiceNumber]; ok {
			invoices[i].Items = append(invoices[i].Items, items...)
		}
	}

	return invoices, skippedInvalid, nil
}

type csvColumnIndexes struct {
	invoice      int
	date         int
	store        int
	items        int
	amount       int
	detailAmount int
	status       int
}

func parseCarrierCommaFormat(text string) ([]ParsedCarrierInvoice, int, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, 0, fmt.Errorf("%w: malformed CSV: %v", ErrInvalidInvoiceCSV, err)
	}

	headerIdx := -1
	for i, rec := range records {
		if !isBlankCSVRow(rec) {
			headerIdx = i
			break
		}
	}
	if headerIdx == -1 {
		return nil, 0, fmt.Errorf("%w: empty CSV", ErrInvalidInvoiceCSV)
	}

	cols := resolveCarrierCSVColumns(records[headerIdx])
	if cols.invoice < 0 || cols.date < 0 || cols.amount < 0 {
		return nil, 0, fmt.Errorf("%w: missing required header columns (invoice number, date, amount)", ErrInvalidInvoiceCSV)
	}

	dataRows := 0
	skippedInvalid := 0
	isItemized := cols.detailAmount >= 0
	invoices := make([]ParsedCarrierInvoice, 0)
	groupedIdx := make(map[string]int)
	groupedCents := make([]money.Cents, 0)

	for _, rec := range records[headerIdx+1:] {
		if isBlankCSVRow(rec) || isMOFFooterRow(rec) {
			continue
		}
		dataRows++
		if dataRows > MaxInvoiceCSVRows {
			return nil, 0, fmt.Errorf("%w: exceeds maximum of %d rows", ErrInvalidInvoiceCSV, MaxInvoiceCSVRows)
		}

		if cols.status >= 0 && isVoidedInvoiceStatus(csvCell(rec, cols.status)) {
			continue
		}

		invNo := normalizeInvoiceNumber(csvCell(rec, cols.invoice))
		invDate, okDate := parseCarrierDate(csvCell(rec, cols.date))
		if !twInvoiceNoRegex.MatchString(invNo) || !okDate {
			skippedInvalid++
			continue
		}

		if isItemized {
			signedAmt, okSigned := parseSignedCarrierAmount(csvCell(rec, cols.amount))
			if !okSigned {
				skippedInvalid++
				continue
			}

			itemName := csvCell(rec, cols.items)
			if idx, exists := groupedIdx[invNo]; exists {
				groupedCents[idx] += money.FromFloat(signedAmt)
				if signedAmt > 0 && itemName != "" {
					invoices[idx].Items = append(invoices[idx].Items, itemName)
				} else if signedAmt < 0 && itemName != "" {
					invoices[idx].Items = removeOneMatchingItem(invoices[idx].Items, itemName)
				}
			} else {
				var items []string
				if signedAmt > 0 && itemName != "" {
					items = []string{itemName}
				}
				groupedIdx[invNo] = len(invoices)
				groupedCents = append(groupedCents, money.FromFloat(signedAmt))
				invoices = append(invoices, ParsedCarrierInvoice{
					InvoiceNumber: invNo,
					Date:          invDate,
					StoreName:     csvCell(rec, cols.store),
					Items:         items,
				})
			}
			continue
		}

		amount, okAmt := parseCarrierAmount(csvCell(rec, cols.amount))
		if !okAmt {
			skippedInvalid++
			continue
		}

		invoices = append(invoices, ParsedCarrierInvoice{
			InvoiceNumber: invNo,
			Date:          invDate,
			Amount:        amount,
			StoreName:     csvCell(rec, cols.store),
			Items:         splitCarrierItems(csvCell(rec, cols.items)),
		})
	}

	if dataRows == 0 {
		return nil, 0, fmt.Errorf("%w: no invoice data rows found", ErrInvalidInvoiceCSV)
	}

	if isItemized {
		valid := make([]ParsedCarrierInvoice, 0, len(invoices))
		for i, inv := range invoices {
			inv.Amount = groupedCents[i].Float64()
			if inv.Amount <= 0 || inv.Amount > 1e9 {
				skippedInvalid++
				continue
			}
			valid = append(valid, inv)
		}
		return valid, skippedInvalid, nil
	}

	return invoices, skippedInvalid, nil
}

func resolveCarrierCSVColumns(header []string) csvColumnIndexes {
	cols := csvColumnIndexes{
		invoice:      -1,
		date:         -1,
		store:        -1,
		items:        -1,
		amount:       -1,
		detailAmount: -1,
		status:       -1,
	}

	for i, raw := range header {
		h := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF")))
		switch h {
		case "發票號碼", "發票字軌號碼", "invoice_number", "invoice":
			if cols.invoice < 0 {
				cols.invoice = i
			}
		case "發票日期", "消費日期", "日期", "date":
			if cols.date < 0 {
				cols.date = i
			}
		case "商店名稱", "商店店名", "賣方名稱", "商家", "store", "merchant":
			if cols.store < 0 {
				cols.store = i
			}
		case "品項", "品名", "消費明細", "消費明細_品名", "備註", "note", "items":
			if cols.items < 0 {
				cols.items = i
			}
		case "總金額", "發票金額", "金額", "amount", "total":
			if cols.amount < 0 {
				cols.amount = i
			}
		case "消費明細_金額":
			if cols.detailAmount < 0 {
				cols.detailAmount = i
			}
		case "發票狀態", "狀態", "status":
			if cols.status < 0 {
				cols.status = i
			}
		}
	}

	return cols
}

func isBlankCSVRow(rec []string) bool {
	for _, cell := range rec {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func csvCell(rec []string, idx int) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}

func splitCarrierItems(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == '、' || r == ';'
	})
	items := make([]string, 0, len(parts))
	for _, p := range parts {
		if clean := strings.TrimSpace(p); clean != "" {
			items = append(items, clean)
		}
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

func normalizeInvoiceNumber(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func isVoidedInvoiceStatus(status string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return false
	}
	return strings.Contains(s, "作廢") || strings.Contains(s, "void")
}

func isMOFFooterRow(rec []string) bool {
	nonEmpty := 0
	first := ""
	for _, cell := range rec {
		trimmed := strings.TrimSpace(cell)
		if trimmed != "" {
			if first == "" {
				first = trimmed
			}
			nonEmpty++
		}
	}
	if nonEmpty == 0 || nonEmpty >= 3 {
		return false
	}
	return strings.HasPrefix(first, "捐贈") || strings.HasPrefix(first, "注意")
}

func removeOneMatchingItem(items []string, target string) []string {
	for i, it := range items {
		if it == target {
			return append(items[:i], items[i+1:]...)
		}
	}
	return items
}

func parseSignedCarrierAmount(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, false
	}
	val, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || math.Abs(val) > 1e9 {
		return 0, false
	}
	return round2(val), true
}

func parseCarrierAmount(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, false
	}
	val, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 || val > 1e9 {
		return 0, false
	}
	rounded := round2(val)
	if rounded <= 0 || rounded > 1e9 {
		return 0, false
	}
	return rounded, true
}

func parseCarrierDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if idx := strings.IndexAny(s, " T"); idx > 0 {
		s = s[:idx]
	}

	var year, month, day int
	if strings.ContainsAny(s, "/-") {
		parts := strings.Split(strings.ReplaceAll(s, "-", "/"), "/")
		if len(parts) != 3 {
			return time.Time{}, false
		}
		var errY, errM, errD error
		year, errY = strconv.Atoi(strings.TrimSpace(parts[0]))
		month, errM = strconv.Atoi(strings.TrimSpace(parts[1]))
		day, errD = strconv.Atoi(strings.TrimSpace(parts[2]))
		if errY != nil || errM != nil || errD != nil || year <= 0 {
			return time.Time{}, false
		}
	} else {
		if !isAllASCIIDigits(s) {
			return time.Time{}, false
		}
		var errY, errM, errD error
		switch len(s) {
		case 8:
			year, errY = strconv.Atoi(s[0:4])
			month, errM = strconv.Atoi(s[4:6])
			day, errD = strconv.Atoi(s[6:8])
		case 7:
			year, errY = strconv.Atoi(s[0:3])
			month, errM = strconv.Atoi(s[3:5])
			day, errD = strconv.Atoi(s[5:7])
		default:
			return time.Time{}, false
		}
		if errY != nil || errM != nil || errD != nil || year <= 0 {
			return time.Time{}, false
		}
	}

	if year < 1911 {
		year += 1911
	}
	if year < 1912 || year > 2100 || month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}

	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if d.Year() != year || int(d.Month()) != month || d.Day() != day {
		return time.Time{}, false
	}
	return d, true
}

func isAllASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
