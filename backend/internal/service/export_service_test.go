package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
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
			ID:       testutil.UUID(1),
			Type:     model.TypeExpense,
			Category: &model.Category{Name: "=Food"},
			Amount:   12.5,
			Date:     &d,
			Note:     "@SUM(A1)",
		},
		{
			ID:       testutil.UUID(2),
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
	if !strings.HasPrefix(pdf, "%PDF-1.") {
		t.Fatalf("expected %%PDF-1.x header, got %q", pdf[:min(len(pdf), 20)])
	}
	if !strings.Contains(pdf, "%%EOF") {
		t.Fatalf("expected %%%%EOF trailer, got tail %q", pdf[max(0, len(pdf)-20):])
	}
	for _, token := range []string{"xref", "trailer", "startxref", "/Subtype /Type0", "/Subtype /Image"} {
		if !strings.Contains(pdf, token) {
			t.Fatalf("expected PDF to contain %q", token)
		}
	}
	// 80 rows span 3 pages with dynamic height-based pagination
	if !strings.Contains(pdf, "/Count 3") {
		t.Fatalf("expected 3 pages (/Count 3) for 80 rows, got:\n%s", pdf[:min(len(pdf), 600)])
	}

	// Empty rows should still produce a valid 1-page PDF
	emptyBuf, err := GenerateStatementPDF("Money Manager Statement", "Empty", headers, nil, summary)
	if err != nil {
		t.Fatalf("GenerateStatementPDF empty failed: %v", err)
	}
	emptyPDF := emptyBuf.String()
	if !strings.HasPrefix(emptyPDF, "%PDF-1.") || !strings.Contains(emptyPDF, "/Count 1") || !strings.Contains(emptyPDF, "%%EOF") {
		t.Fatalf("expected valid 1-page PDF for empty rows")
	}
}

func TestGenerateStatementPDFCJKUnicode(t *testing.T) {
	headers := []string{"No.", "Date", "Category", "Note", "Type", "Income", "Expense", "Balance"}
	rows := [][]string{
		{"1", "2026-03-15", "Food", "統一超商股份有限公司新竹市第八十九分公司 - POLYWELL USB 3.1 Gen1 集線器與咖啡", "Expense", "", "87.00", "3890.00"},
	}

	buf, err := GenerateStatementPDF("Money Manager Statement", "Account: Steven Rhenaldy 蘇年餘 | Period: All dates | Currency: TWD", headers, rows, []string{
		"Transactions: 1",
		"Total Income: TWD 0.00",
		"Total Expense: TWD 87.00",
		"Net Balance: TWD -87.00",
	})
	if err != nil {
		t.Fatalf("GenerateStatementPDF failed: %v", err)
	}

	pdf := buf.String()
	for _, token := range []string{"/Subtype /Type0", "/Subtype /CIDFontType2", "/Subtype /Image", "%%EOF"} {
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
			ID:       testutil.UUID(1),
			Type:     model.TypeExpense,
			Category: &model.Category{Name: "=Food"},
			Amount:   12.5,
			Date:     &d,
			Note:     "@SUM(A1)",
		},
	}

	buf, err := buildExcelBuffer(user, txs, nil)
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

// fakeNoteExportSource returns notes for each view and records the calls it got.
type fakeNoteExportSource struct {
	active   []model.Note
	archived []model.Note
	views    []string
	tags     []string
}

func (f *fakeNoteExportSource) List(_ context.Context, _ uuid.UUID, view, _, tag string, offset, limit int) ([]model.Note, error) {
	f.views = append(f.views, view)
	f.tags = append(f.tags, tag)
	src := f.active
	if view == model.NoteViewArchived {
		src = f.archived
	}
	if offset >= len(src) {
		return nil, nil
	}
	end := offset + limit
	if end > len(src) {
		end = len(src)
	}
	return src[offset:end], nil
}

func TestLoadExportNotesActiveAndArchivedOnly(t *testing.T) {
	activeID, archivedID := uuid.New(), uuid.New()
	src := &fakeNoteExportSource{
		active:   []model.Note{{ID: activeID, Body: "active one"}},
		archived: []model.Note{{ID: archivedID, Body: "archived one"}},
	}
	svc := &ExportService{}
	svc.SetNoteRepository(src)

	notes, err := svc.loadExportNotes(context.Background(), testutil.UUID(5), "")
	if err != nil {
		t.Fatalf("loadExportNotes: %v", err)
	}
	if len(notes) != 2 || notes[0].ID != activeID || notes[1].ID != archivedID {
		t.Fatalf("notes = %+v, want active then archived", notes)
	}
	for _, v := range src.views {
		if v == model.NoteViewTrash {
			t.Fatalf("trash must not be exported, views=%v", src.views)
		}
	}
}

func TestLoadExportNotesPagesThroughLargeSets(t *testing.T) {
	many := make([]model.Note, exportNotePage+3)
	for i := range many {
		many[i] = model.Note{ID: uuid.New(), Body: "n"}
	}
	src := &fakeNoteExportSource{active: many}
	svc := &ExportService{}
	svc.SetNoteRepository(src)

	notes, err := svc.loadExportNotes(context.Background(), testutil.UUID(5), "tokyo")
	if err != nil {
		t.Fatalf("loadExportNotes: %v", err)
	}
	if len(notes) != len(many) {
		t.Fatalf("got %d notes, want %d (all pages)", len(notes), len(many))
	}
	for _, tag := range src.tags {
		if tag != "tokyo" {
			t.Fatalf("tag filter not passed through, tags=%v", src.tags)
		}
	}
}

func TestLoadExportNotesWithoutRepositoryIsEmpty(t *testing.T) {
	svc := &ExportService{}
	notes, err := svc.loadExportNotes(context.Background(), testutil.UUID(5), "")
	if err != nil || notes != nil {
		t.Fatalf("without a note source, want no notes and no error, got %v %v", notes, err)
	}
}

func TestBuildExcelBufferNotesSheet(t *testing.T) {
	user := &model.User{
		DisplayName: "Alice",
		Currency:    &model.Currency{Code: "USD", Symbol: "$", Decimals: 2},
	}
	archivedAt := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	notes := []model.Note{
		{ID: uuid.New(), Body: "=HYPERLINK(\"evil\")\nsecond line", Tags: []byte(`["trip"]`), Pinned: true,
			CreatedAt: time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)},
		{ID: uuid.New(), Body: "old packing list", ArchivedAt: &archivedAt,
			CreatedAt: time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC)},
	}

	buf, err := buildExcelBuffer(user, nil, notes)
	if err != nil {
		t.Fatalf("buildExcelBuffer: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()

	want := map[string]string{
		"F2": "'=HYPERLINK(\"evil\")\nsecond line",
		"C2": "Active",
		"D2": "Yes",
		"E2": "#trip",
		"C3": "Archived",
		"F3": "old packing list",
		"B2": "2026-03-15 10:30",
	}
	for cell, value := range want {
		got, err := f.GetCellValue("Notes", cell)
		if err != nil {
			t.Fatalf("get %s: %v", cell, err)
		}
		if got != value {
			t.Errorf("Notes!%s = %q, want %q", cell, got, value)
		}
	}
}

func TestBuildExcelBufferNoNotesNoSheet(t *testing.T) {
	user := &model.User{Currency: &model.Currency{Code: "USD", Symbol: "$", Decimals: 2}}
	buf, err := buildExcelBuffer(user, nil, nil)
	if err != nil {
		t.Fatalf("buildExcelBuffer: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()
	for _, name := range f.GetSheetList() {
		if name == "Notes" {
			t.Fatalf("Notes sheet should be left out when there are no notes")
		}
	}
}
