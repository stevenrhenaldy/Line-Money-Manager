package bot

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
)

func TestParseQuickEntry(t *testing.T) {
	entry, ok := ParseQuickEntry("lunch 150 beef noodles")
	if !ok {
		t.Fatalf("expected valid quick entry")
	}
	if entry.Amount != 150 || entry.Note != "beef noodles" || entry.CandidateKeywords[0] != "lunch" {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	entry2, ok := ParseQuickEntry("other expense 2,500")
	if !ok {
		t.Fatalf("expected valid quick entry with comma amount")
	}
	if entry2.Amount != 2500 || entry2.Note != "other expense" || entry2.CandidateKeywords[0] != "other expense" {
		t.Fatalf("unexpected entry2: %+v", entry2)
	}

	entry3, ok := ParseQuickEntry("coffee 12.50 oat latte")
	if !ok {
		t.Fatalf("expected valid quick entry with decimal amount")
	}
	if entry3.Amount != 12.50 || entry3.Note != "oat latte" || entry3.CandidateKeywords[0] != "coffee" {
		t.Fatalf("unexpected entry3: %+v", entry3)
	}

	entry4, ok := ParseQuickEntry("shopping 1,250.75")
	if !ok {
		t.Fatalf("expected valid quick entry with comma decimal amount")
	}
	if entry4.Amount != 1250.75 || entry4.Note != "shopping" || entry4.CandidateKeywords[0] != "shopping" {
		t.Fatalf("unexpected entry4: %+v", entry4)
	}

	// Explicit +income prefix on keyword
	inc1, ok := ParseQuickEntry("+salary 4500")
	if !ok || inc1.Amount != 4500 || inc1.Note != "salary" {
		t.Fatalf("unexpected +salary 4500: %+v (ok=%v)", inc1, ok)
	}
	if inc1.ExplicitType == nil || *inc1.ExplicitType != model.TypeIncome {
		t.Fatalf("expected ExplicitType TypeIncome, got %v", inc1.ExplicitType)
	}

	// Explicit + on amount
	inc2, ok := ParseQuickEntry("salary +4500")
	if !ok || inc2.Amount != 4500 || inc2.ExplicitType == nil || *inc2.ExplicitType != model.TypeIncome {
		t.Fatalf("unexpected salary +4500: %+v (ok=%v)", inc2, ok)
	}

	// Amount-first & currency symbol patterns
	rev1, ok := ParseQuickEntry("12.50 lunch")
	if !ok || rev1.Amount != 12.50 || rev1.Note != "lunch" {
		t.Fatalf("unexpected 12.50 lunch: %+v (ok=%v)", rev1, ok)
	}

	rev2, ok := ParseQuickEntry("NT$150 牛肉麵")
	if !ok || rev2.Amount != 150 || !rev2.HasCurrencySymbol || rev2.Note != "牛肉麵" {
		t.Fatalf("unexpected NT$150 牛肉麵: %+v (ok=%v)", rev2, ok)
	}

	// Compact/glued CJK & ASCII tokens
	glued1, ok := ParseQuickEntry("午餐150")
	if !ok || glued1.Amount != 150 || glued1.Note != "午餐" {
		t.Fatalf("unexpected 午餐150: %+v (ok=%v)", glued1, ok)
	}

	glued2, ok := ParseQuickEntry("+薪水45000")
	if !ok || glued2.Amount != 45000 || glued2.Note != "薪水" || glued2.ExplicitType == nil || *glued2.ExplicitType != model.TypeIncome {
		t.Fatalf("unexpected +薪水45000: %+v (ok=%v)", glued2, ok)
	}

	// Leading multi-word note + trailing category
	multi, ok := ParseQuickEntry("team lunch 12.50 food")
	if !ok || multi.Amount != 12.50 || multi.Note != "team lunch food" {
		t.Fatalf("unexpected team lunch 12.50 food: %+v (ok=%v)", multi, ok)
	}

	// Reject non-transaction inputs
	for _, bad := range []string{"hello world", "call 0912345678", "meeting 14:30", "150", ""} {
		if got, ok := ParseQuickEntry(bad); ok {
			t.Fatalf("expected false for %q, got %+v", bad, got)
		}
	}
}

func makeTestCategory(id uuid.UUID, userID *uuid.UUID, txType model.TransactionType, name string, aliases ...string) model.Category {
	raw, _ := json.Marshal(aliases)
	return model.Category{
		ID:      id,
		UserID:  userID,
		Type:    txType,
		Name:    name,
		Aliases: datatypes.JSON(raw),
	}
}

func TestMatchBestCategory(t *testing.T) {
	uid := testutil.UUID(42)
	categories := []model.Category{
		makeTestCategory(testutil.UUID(1), nil, model.TypeIncome, "salary", "paycheck", "薪水", "工資", "gaji"),
		makeTestCategory(testutil.UUID(4), nil, model.TypeIncome, "other income"),
		makeTestCategory(testutil.UUID(5), nil, model.TypeExpense, "food", "lunch", "dinner", "coffee", "午餐", "牛肉麵", "makan"),
		makeTestCategory(testutil.UUID(6), nil, model.TypeExpense, "transport", "mrt", "uber", "taxi"),
		makeTestCategory(testutil.UUID(11), nil, model.TypeExpense, "other expense"),
		makeTestCategory(testutil.UUID(20), &uid, model.TypeExpense, "pets", "cat food", "vet"),
		makeTestCategory(testutil.UUID(21), &uid, model.TypeIncome, "side hustle", "freelance"),
	}

	cases := []struct {
		name     string
		input    string
		wantID   uuid.UUID
		wantName string
	}{
		{"simple expense alias", "lunch 12.50", testutil.UUID(5), "food"},
		{"explicit +salary", "+salary 4500", testutil.UUID(1), "salary"},
		{"amount-first currency CJK", "NT$150 牛肉麵", testutil.UUID(5), "food"},
		{"glued CJK", "午餐150", testutil.UUID(5), "food"},
		{"glued +income", "+薪水45000", testutil.UUID(1), "salary"},
		{"custom category alias", "cat food 25", testutil.UUID(20), "pets"},
		{"custom income category", "+freelance 500", testutil.UUID(21), "side hustle"},
		{"typo tolerance salary", "slary +4500", testutil.UUID(1), "salary"},
		{"typo tolerance transport", "trnsport 20", testutil.UUID(6), "transport"},
		{"explicit + unknown falls back to other income", "+gift 100", testutil.UUID(4), "other income"},
		{"currency symbol unknown falls back to other expense", "boba $5.50", testutil.UUID(11), "other expense"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry, ok := ParseQuickEntry(tc.input)
			if !ok {
				t.Fatalf("ParseQuickEntry(%q) returned false", tc.input)
			}
			got := MatchBestCategory(entry, categories)
			if got == nil {
				t.Fatalf("MatchBestCategory(%q) returned nil", tc.input)
			}
			if got.ID != tc.wantID || got.Name != tc.wantName {
				t.Fatalf("MatchBestCategory(%q) = (%d, %q), want (%d, %q)", tc.input, got.ID, got.Name, tc.wantID, tc.wantName)
			}
		})
	}

	// Casual sentence with a plain number and no matching category/currency/sign should NOT match
	casual, ok := ParseQuickEntry("see you at 7")
	if ok {
		if got := MatchBestCategory(casual, categories); got != nil {
			t.Fatalf("expected nil match for casual sentence 'see you at 7', got %+v", got)
		}
	}
}

func TestParseQuickEntry_IgnoresMultilineAndLiffSummaries(t *testing.T) {
	samples := []string{
		"Money Manager — December 2026\nIncome: NT$4,064.00\nExpenses: NT$174.00\nBalance: NT$3,890.00\n\nSpending Breakdown:\n- Food: NT$174.00 (100.0%)",
		"記帳管家 — 2026年12月\n收入: NT$4,064\n支出: NT$174\n結餘: NT$3,890",
		"Recorded Expense\nAmount: NT$174\nNote: Lunch",
		"line one 50\r\nline two 100",
	}

	for _, sample := range samples {
		if entry, ok := ParseQuickEntry(sample); ok {
			t.Fatalf("expected multiline/LIFF message to be ignored, got %+v", entry)
		}
	}

	for _, shared := range []string{
		"Money Manager — December 2026",
		"記帳管家 — 2026年12月",
		"Recorded Expense",
		"已記錄支出",
		"Tercatat: Pengeluaran",
	} {
		if !isLiffSharedMessage(shared) {
			t.Fatalf("expected isLiffSharedMessage(%q) = true", shared)
		}
	}

	if isLiffSharedMessage("lunch 120") {
		t.Fatalf("expected isLiffSharedMessage(%q) = false", "lunch 120")
	}
}

// TestParseAmountTokenSeparators covers Indonesian (50.000, 12,50) and Taiwan/US
// (50,000, 12.50) number styles.
func TestParseAmountTokenSeparators(t *testing.T) {
	tests := []struct {
		in     string
		want   float64
		wantOK bool
	}{
		// Plain and Taiwan/US style
		{"150", 150, true},
		{"12.50", 12.5, true},
		{"1,200", 1200, true},
		{"1,500,000", 1500000, true},
		{"10,000.50", 10000.5, true},
		{"NT$1,200", 1200, true},
		// Indonesian style
		{"50.000", 50000, true},
		{"Rp50.000", 50000, true},
		{"1.500.000", 1500000, true},
		{"10.000,50", 10000.5, true},
		{"12,50", 12.5, true},
		{"12,5", 12.5, true},
		// Edge cases
		{"0.500", 0.5, true},
		{"0,50", 0.5, true},
		{"1.2345", 1.23, true},
		{"1.5.0", 0, false},
		{"1,000.000,5", 0, false},
		{"10.00,5", 0, false},
		{"0912345678", 0, false},
		{"12:30", 0, false},
	}
	for _, tc := range tests {
		got, _, _, ok := parseAmountToken(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("parseAmountToken(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

// TestParseIndonesianAmountsInMessages checks whole chat messages and IOUs.
func TestParseIndonesianAmountsInMessages(t *testing.T) {
	entry, ok := ParseQuickEntry("makan 25.000")
	if !ok || entry.Amount != 25000 {
		t.Fatalf("makan 25.000 = %+v ok=%v, want 25000", entry, ok)
	}
	entry, ok = ParseQuickEntry("bensin Rp1.250.000 full tank")
	if !ok || entry.Amount != 1250000 {
		t.Fatalf("bensin Rp1.250.000 = %+v ok=%v, want 1250000", entry, ok)
	}
	debt, ok := ParseDebtQuickEntry("pinjem joel 50.000")
	if !ok || debt.Amount != 50000 {
		t.Fatalf("pinjem joel 50.000 = %+v ok=%v, want 50000", debt, ok)
	}
}
