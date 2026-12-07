package service

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/xuri/excelize/v2"
)

func TestSanitizeCSVCell(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "equals", in: "=cmd()", want: "'=cmd()"},
		{name: "plus", in: "+1+1", want: "'+1+1"},
		{name: "minus", in: "-1+1", want: "'-1+1"},
		{name: "at", in: "@SUM(A1)", want: "'@SUM(A1)"},
		{name: "tab formula", in: "\t=1", want: "'\t=1"},
		{name: "cr formula", in: "\r=1", want: "'\r=1"},
		{name: "leading space formula", in: " =SUM(A1:A2)", want: "' =SUM(A1:A2)"},
		{name: "normal text", in: "Coffee with friends", want: "Coffee with friends"},
		{name: "unicode text", in: "Lunch at Café", want: "Lunch at Café"},
		{name: "numeric string", in: "125.50", want: "125.50"},
		{name: "empty", in: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeCSVCell(tc.in); got != tc.want {
				t.Fatalf("SanitizeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBuildCSVBufferSanitizesCells(t *testing.T) {
	d := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	user := &model.User{
		DisplayName: "Alice",
		Currency:    &model.Currency{Code: "USD", Symbol: "$", Decimals: 2},
	}
	txs := []model.Transaction{
		{
			ID:       1,
			Type:     model.TypeExpense,
			Category: &model.Category{Name: "=Food"},
			Amount:   12.5,
			Date:     &d,
			Note:     "@SUM(A1)",
		},
		{
			ID:       2,
			Type:     model.TypeIncome,
			Category: &model.Category{Name: "Salary"},
			Amount:   100,
			Date:     &d,
			Note:     "Monthly paycheck",
		},
	}

	buf, err := buildCSVBuffer(user, txs)
	if err != nil {
		t.Fatalf("buildCSVBuffer failed: %v", err)
	}

	records, err := csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll()
	if err != nil {
		t.Fatalf("parse generated CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 CSV rows (header + 2 txs), got %d", len(records))
	}
	if records[1][2] != "'=Food" {
		t.Fatalf("expected sanitized category '=Food, got %q", records[1][2])
	}
	if records[1][3] != "'@SUM(A1)" {
		t.Fatalf("expected sanitized note '@SUM(A1), got %q", records[1][3])
	}
	if records[2][3] != "Monthly paycheck" {
		t.Fatalf("expected untouched note, got %q", records[2][3])
	}
	if records[2][8] != "87.50" {
		t.Fatalf("expected running balance 87.50, got %q", records[2][8])
	}
}

func TestGenerateStatementPDFSingleAndMultiPage(t *testing.T) {
	headers := []string{"No.", "Date", "Category", "Note", "Type", "Income", "Expense", "Balance"}
	summary := []string{"Transactions: 80", "Total Income: USD 1000.00", "Total Expense: USD 400.00", "Net Balance: USD 600.00"}

	rows := make([][]string, 0, 80)
	for i := 1; i <= 80; i++ {
		rows = append(rows, []string{
			fmt.Sprintf("%d", i),
			"2026-03-01",
			"Food (Dining)",
			fmt.Sprintf("Café latte #%d \\ special", i),
			"Expense",
			"",
			"5.00",
			fmt.Sprintf("%.2f", float64(i)*-5),
		})
	}

	buf, err := GenerateStatementPDF("Money Manager Statement", "Account: Alice (Test)", headers, rows, summary)
	if err != nil {
		t.Fatalf("GenerateStatementPDF failed: %v", err)
	}

	pdf := buf.String()
	if !strings.HasPrefix(pdf, "%PDF-1.4\n") {
		t.Fatalf("expected %%PDF-1.4 header, got %q", pdf[:min(len(pdf), 20)])
	}
	if !strings.HasSuffix(pdf, "%%EOF\n") {
		t.Fatalf("expected %%%%EOF trailer, got tail %q", pdf[max(0, len(pdf)-20):])
	}
	for _, token := range []string{"xref\n", "trailer\n", "startxref\n", "/BaseFont /Helvetica", "/BaseFont /Helvetica-Bold"} {
		if !strings.Contains(pdf, token) {
			t.Fatalf("expected PDF to contain %q", token)
		}
	}
	// 80 rows at 36 rows/page => 3 pages
	if !strings.Contains(pdf, "/Count 3") {
		t.Fatalf("expected 3 pages (/Count 3) for 80 rows, got:\n%s", pdf[:min(len(pdf), 600)])
	}
	if !strings.Contains(pdf, "Page 3 of 3") {
		t.Fatalf("expected Page 3 of 3 footer")
	}
	// Escaped parentheses for ASCII and /F3 UTF-16BE hex for non-ASCII 'é' in Café
	if !strings.Contains(pdf, `Food \(Dining\)`) {
		t.Fatalf("expected escaped parentheses in PDF stream")
	}
	if !strings.Contains(pdf, `/F3 8.0 Tf`) || !strings.Contains(pdf, `00430061006600E9`) {
		t.Fatalf("expected /F3 UTF-16BE hex for Café in PDF stream")
	}

	// Empty rows should still produce a valid 1-page PDF
	emptyBuf, err := GenerateStatementPDF("Money Manager Statement", "Empty", headers, nil, summary)
	if err != nil {
		t.Fatalf("GenerateStatementPDF empty failed: %v", err)
	}
	emptyPDF := emptyBuf.String()
	if !strings.HasPrefix(emptyPDF, "%PDF-1.4\n") || !strings.Contains(emptyPDF, "/Count 1") || !strings.HasSuffix(emptyPDF, "%%EOF\n") {
		t.Fatalf("expected valid 1-page PDF for empty rows")
	}
}

func TestGenerateStatementPDFCJKUnicode(t *testing.T) {
	headers := []string{"No.", "Date", "Category", "Note", "Type", "Income", "Expense", "Balance"}
	rows := [][]string{
		{"1", "2026-03-15", "Food", "牛肉麵", "Expense", "", "180.00", "-180.00"},
	}

	buf, err := GenerateStatementPDF("Money Manager Statement", "Account: Alice", headers, rows, nil)
	if err != nil {
		t.Fatalf("GenerateStatementPDF failed: %v", err)
	}

	pdf := buf.String()
	for _, token := range []string{"/Encoding /UniCNS-UTF16-H", "/BaseFont /MHei-Medium", "/F3 5 0 R", "<725B80899EB5>"} {
		if !strings.Contains(pdf, token) {
			t.Fatalf("expected CJK PDF to contain %q", token)
		}
	}
}

func TestBuildExcelBufferSanitizesFormulas(t *testing.T) {
	d := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	user := &model.User{
		DisplayName: "Alice",
		Currency:    &model.Currency{Code: "USD", Symbol: "$", Decimals: 2},
	}
	txs := []model.Transaction{
		{
			ID:       1,
			Type:     model.TypeExpense,
			Category: &model.Category{Name: "=Food"},
			Amount:   12.5,
			Date:     &d,
			Note:     "@SUM(A1)",
		},
	}

	buf, err := buildExcelBuffer(user, txs)
	if err != nil {
		t.Fatalf("buildExcelBuffer failed: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("open generated xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()

	catCell, err := f.GetCellValue("Transactions", "C2")
	if err != nil {
		t.Fatalf("get C2: %v", err)
	}
	if catCell != "'=Food" {
		t.Fatalf("C2 = %q, want '=Food", catCell)
	}

	noteCell, err := f.GetCellValue("Transactions", "D2")
	if err != nil {
		t.Fatalf("get D2: %v", err)
	}
	if noteCell != "'@SUM(A1)" {
		t.Fatalf("D2 = %q, want '@SUM(A1)", noteCell)
	}
}
