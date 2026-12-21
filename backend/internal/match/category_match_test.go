package match

import (
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/datatypes"
)

func TestCategoryTargets(t *testing.T) {
	if got := CategoryTargets(nil); got != nil {
		t.Fatalf("expected nil for nil category, got %v", got)
	}

	cat := &model.Category{
		Name:    " Food ",
		Aliases: datatypes.JSON(`["Lunch", "food", " 午餐 ", ""]`),
	}
	got := CategoryTargets(cat)
	want := []string{"food", "lunch", "午餐"}
	if len(got) != len(want) {
		t.Fatalf("CategoryTargets = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("target[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestScoreKeyword(t *testing.T) {
	cases := []struct {
		name      string
		kw        string
		target    string
		allowTypo bool
		want      int
	}{
		{"exact", "Food", "food", false, 100},
		{"prefix", "lun", "lunch", false, 80},
		{"substring ascii >=3", "nch", "lunch", false, 65},
		{"substring ascii <3 rejected", "nc", "lunch", false, 0},
		{"substring non-ascii >=2", "牛肉", "紅燒牛肉麵", false, 65},
		{"substring non-ascii <2 rejected", "肉", "牛肉麵", false, 0},
		{"typo disabled", "lnch", "lunch", false, 0},
		{"typo dist 1 enabled", "lnch", "lunch", true, 55},
		{"typo dist 2 long word", "restorant", "restaurant", true, 40},
		{"empty", "", "food", true, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ScoreKeyword(tc.kw, tc.target, tc.allowTypo); got != tc.want {
				t.Errorf("ScoreKeyword(%q, %q, %v) = %d, want %d", tc.kw, tc.target, tc.allowTypo, got, tc.want)
			}
		})
	}
}
