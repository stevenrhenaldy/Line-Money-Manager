package bot

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

func TestParseSplitCommand(t *testing.T) {
	isCategory := func(phrase string) bool {
		switch strings.ToLower(phrase) {
		case "dinner", "makan", "makan malam", "晚餐":
			return true
		}
		return false
	}

	tests := []struct {
		input  string
		total  float64
		note   string
		people string
	}{
		{"split 1200 dinner Alex Budi", 1200, "dinner", "Alex|Budi"},
		{"Split bill 1200 dinner Alex Budi", 1200, "dinner", "Alex|Budi"},
		{"split dinner 1200 Alex Budi", 1200, "dinner", "Alex|Budi"},
		{"split Alex Budi 1200 dinner", 1200, "dinner", "Alex|Budi"},
		{"split 1200 karaoke with Alex and Budi", 1200, "karaoke", "Alex|Budi"},
		{"split 1200 with Alex Budi", 1200, "", "Alex|Budi"},
		{"split karaoke with Alex 1200", 1200, "karaoke", "Alex"},
		{"split karaoke 1200 with @Alex, Budi", 1200, "karaoke", "Alex|Budi"},
		{"split NT$1,200 dinner Alex Tan, Budi & Cindy Lee", 1200, "dinner", "Alex Tan|Budi|Cindy Lee"},
		{"split 1200 dinner Alex Tan, Budi, and Cindy Lee", 1200, "dinner", "Alex Tan|Budi|Cindy Lee"},
		{"split 1200 dinner Alex,Budi ,Cindy", 1200, "dinner", "Alex|Budi|Cindy"},
		{"split 1200 dinner me Alex", 1200, "dinner", "Alex"},
		{"split 1200 dinner Alex Budi #trip", 1200, "dinner #trip", "Alex|Budi"},
		{"patungan 120.000 makan malam Alex Budi", 120000, "makan malam", "Alex|Budi"},
		{"patungan 120000 makan sama Alex Budi", 120000, "makan", "Alex|Budi"},
		{"patungan 120000 makan Alex sama Budi", 120000, "makan", "Alex|Budi"},
		{"patungan 120000 nonton dengan Alex dan Budi", 120000, "nonton", "Alex|Budi"},
		{"分帳 1200 晚餐 小明 和 小華", 1200, "晚餐", "小明|小華"},
		{"分帳1200 晚餐 跟小明 小華", 1200, "晚餐", "小明|小華"},
		{"分帳 1200 晚餐 跟 小明、小華", 1200, "晚餐", "小明|小華"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			cmd, isSplit := ParseSplitCommand(tt.input, isCategory)
			if !isSplit || cmd == nil {
				t.Fatalf("got cmd=%v isSplit=%v", cmd, isSplit)
			}
			if cmd.Total != tt.total || cmd.Note != tt.note || strings.Join(cmd.People, "|") != tt.people {
				t.Errorf("got total=%v note=%q people=%q", cmd.Total, cmd.Note, strings.Join(cmd.People, "|"))
			}
		})
	}

	// It is money, so an unclear message gets a question, never a guess.
	for _, input := range []string{
		"split 1200 Alex Budi",
		"split 1200 dinner",
		"split 1200",
		"split karaoke 1200 Alex Budi",
		"split 1200 dinner Alex 300 Budi 500",
		"patungan 120000 nonton bioskop Alex sama Budi",
	} {
		if cmd, isSplit := ParseSplitCommand(input, isCategory); !isSplit || cmd != nil {
			t.Errorf("%q: got cmd=%+v isSplit=%v, want an unclear split", input, cmd, isSplit)
		}
	}

	for _, input := range []string{"splitter 1200", "lunch 120", "split the plan", "", "split 1200 dinner\nAlex"} {
		if _, isSplit := ParseSplitCommand(input, isCategory); isSplit {
			t.Errorf("%q was read as a split", input)
		}
	}
}

func TestBuildSplitFlex(t *testing.T) {
	split := &dto.SplitBillResponse{TransactionID: uuid.New(), Total: 1200, YourShare: 100}
	for range maxSplitCardPeople + 1 {
		split.Debts = append(split.Debts, dto.DebtItem{Counterparty: "Alex", Amount: 100})
	}
	raw, err := json.Marshal(buildSplitFlex("en", split, "NT$", 0, "https://liff.line.me/x", ""))
	if err != nil {
		t.Fatal(err)
	}
	card := string(raw)
	for _, want := range []string{"NT$1,200", "Your share", "Alex owes you", "+1 more", splitUndoAction, split.TransactionID.String(), "/#/debts"} {
		if !strings.Contains(card, want) {
			t.Errorf("card misses %q", want)
		}
	}
	if got := strings.Count(card, "Alex owes you"); got != maxSplitCardPeople {
		t.Errorf("card lists %d people, want %d", got, maxSplitCardPeople)
	}
}

func TestMatchSplitCategory(t *testing.T) {
	categories := []model.Category{
		{ID: uuid.New(), Name: "food", Type: model.TypeExpense, Aliases: []byte(`["dinner"]`)},
		{ID: uuid.New(), Name: "other expense", Type: model.TypeExpense},
	}
	for note, want := range map[string]string{"dinner": "food", "晚餐": "food", "pizza #trip": "food", "karaoke": "", "": ""} {
		got := ""
		if category := matchSplitCategory(note, categories); category != nil {
			got = category.Name
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", note, got, want)
		}
	}
}
