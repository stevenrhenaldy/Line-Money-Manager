package bot

import (
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

func TestParseDebtQuickEntry(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantOK     bool
		wantDir    string
		wantPerson string
		wantAmount float64
		wantNote   string
	}{
		{
			name:       "english lent with note",
			input:      "lent Alex 500 dinner",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "Alex",
			wantAmount: 500,
			wantNote:   "dinner",
		},
		{
			name:       "english borrowed amount first",
			input:      "borrowed NT$300 Bob taxi",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "Bob",
			wantAmount: 300,
			wantNote:   "taxi",
		},
		{
			name:       "chinese lent",
			input:      "借出 小明 1200 聚餐",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "小明",
			wantAmount: 1200,
			wantNote:   "聚餐",
		},
		{
			name:       "chinese borrowed",
			input:      "借入 Amy 250 計程車",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "Amy",
			wantAmount: 250,
			wantNote:   "計程車",
		},
		{
			name:       "indonesian pinjamkan",
			input:      "pinjamkan Budi 50000 makan",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "Budi",
			wantAmount: 50000,
			wantNote:   "makan",
		},
		{
			name:       "indonesian pinjem borrowed",
			input:      "Pinjem joel 100",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "joel",
			wantAmount: 100,
		},
		{
			name:       "indonesian pinjamin lent",
			input:      "Pinjamin joel 100",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "joel",
			wantAmount: 100,
		},
		{
			name:       "indonesian pinjemin lent amount first",
			input:      "pinjemin 100 joel kopi",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "joel",
			wantAmount: 100,
			wantNote:   "kopi",
		},
		{
			name:       "indonesian dipinjemin borrowed",
			input:      "dipinjemin joel 100",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "joel",
			wantAmount: 100,
		},
		{
			name:       "indonesian kasih pinjam two words",
			input:      "Kasih pinjam joel 100 makan",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "joel",
			wantAmount: 100,
			wantNote:   "makan",
		},
		{
			name:       "indonesian kasbon",
			input:      "kasbon 300 Bob",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "Bob",
			wantAmount: 300,
		},
		{
			name:       "indonesian utang ke person",
			input:      "utang ke joel 100",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "joel",
			wantAmount: 100,
		},
		{
			name:       "indonesian pinjem amount dari person",
			input:      "pinjem 100 dari joel bensin",
			wantOK:     true,
			wantDir:    model.DebtDirectionBorrowed,
			wantPerson: "joel",
			wantAmount: 100,
			wantNote:   "bensin",
		},
		{
			name:       "indonesian ngutangi lent",
			input:      "Ngutangi joel 100",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "joel",
			wantAmount: 100,
		},
		{
			name:       "english lent to person",
			input:      "lent to Alex 500",
			wantOK:     true,
			wantDir:    model.DebtDirectionLent,
			wantPerson: "Alex",
			wantAmount: 500,
		},
		{
			name:   "two-word phrase without person and amount",
			input:  "kasih pinjam joel",
			wantOK: false,
		},
		{
			name:   "normal lunch expense does not match",
			input:  "lunch 120",
			wantOK: false,
		},
		{
			name:   "multiline ignored",
			input:  "lent Alex 500\nborrowed Bob 300",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseDebtQuickEntry(tc.input)
			if ok != tc.wantOK {
				t.Fatalf("ParseDebtQuickEntry(%q) ok = %v, want %v", tc.input, ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.Direction != tc.wantDir || got.Counterparty != tc.wantPerson || got.Amount != tc.wantAmount || got.Note != tc.wantNote {
				t.Fatalf("ParseDebtQuickEntry(%q) = %+v, want dir=%s person=%s amt=%.2f note=%q",
					tc.input, got, tc.wantDir, tc.wantPerson, tc.wantAmount, tc.wantNote)
			}
		})
	}
}

// TestDebtDirectionWords checks the direction of each everyday Indonesian form.
func TestDebtDirectionWords(t *testing.T) {
	lent := []string{
		"pinjamkan", "pinjemin", "pinjamin", "minjemin", "pinjemi", "pinjami",
		"utangin", "hutangin", "ngutangin", "utangi", "hutangi", "ngutangi",
		"kasih pinjam", "kasi pinjem", "ngasih utang", "kasih pinjaman",
	}
	borrowed := []string{
		"pinjam", "pinjem", "minjem", "utang", "hutang", "ngutang", "berutang", "berhutang",
		"kasbon", "dipinjemin", "dipinjami", "diutangin", "dihutangi",
		"dikasih pinjam", "dikasi utang",
	}
	check := func(phrase, want string) {
		got, ok := ParseDebtQuickEntry(phrase + " joel 100")
		if !ok || got.Direction != want || got.Counterparty != "joel" || got.Amount != 100 {
			t.Errorf("%q: got %+v ok=%v, want direction %s for joel 100", phrase, got, ok, want)
		}
	}
	for _, p := range lent {
		check(p, model.DebtDirectionLent)
	}
	for _, p := range borrowed {
		check(p, model.DebtDirectionBorrowed)
	}
}

func TestParseDebtSettleCommand(t *testing.T) {
	cmd1, ok := ParseDebtSettleCommand("settled Alex")
	if !ok || cmd1.Counterparty != "Alex" || cmd1.Amount != nil {
		t.Fatalf("unexpected settled Alex: %+v, ok=%v", cmd1, ok)
	}

	cmd2, ok := ParseDebtSettleCommand("paid Alex 200")
	if !ok || cmd2.Counterparty != "Alex" || cmd2.Amount == nil || *cmd2.Amount != 200 {
		t.Fatalf("unexpected paid Alex 200: %+v, ok=%v", cmd2, ok)
	}

	cmd3, ok := ParseDebtSettleCommand("還清 小明")
	if !ok || cmd3.Counterparty != "小明" || cmd3.Amount != nil {
		t.Fatalf("unexpected 還清 小明: %+v, ok=%v", cmd3, ok)
	}

	if _, ok := ParseDebtSettleCommand("lunch 120"); ok {
		t.Fatalf("lunch 120 should not match settle command")
	}
}
