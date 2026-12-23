package match

import (
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
)

func TestItemsCategory(t *testing.T) {
	cases := []struct {
		name  string
		items []string
		want  string
	}{
		{"drink", []string{"珍珠奶茶"}, "food"},
		{"household", []string{"舒潔衛生紙110抽"}, "shopping"},
		{"fuel", []string{"95無鉛汽油"}, "transport"},
		{"bill", []string{"電信費"}, "bills"},
		{"medicine", []string{"感冒藥"}, "health"},
		{"ticket", []string{"電影票"}, "entertainment"},

		// Lines from real carrier invoices.
		{"pasta", []string{"波隆那風肉醬焗烤麵"}, "food"},
		{"hot dog", []string{"豬肉熱狗&汽水"}, "food"},
		{"whey", []string{"紅牛乳清烏龍奶茶"}, "food"},
		{"cable", []string{"POLYWELL USB3.1 Type-C 3A 0.5~3米 高速傳輸充電線"}, "shopping"},
		{"discount only", []string{"折扣（12％）"}, ""},

		// Named after something else.
		{"coffee machine", []string{"義式咖啡機"}, "shopping"},
		{"milk body wash", []string{"牛奶沐浴乳"}, "shopping"},
		{"jeans", []string{"牛仔褲"}, "shopping"},
		{"herbal ribs", []string{"藥燉排骨"}, "food"},
		{"food delivery", []string{"Uber Eats"}, "food"},
		{"tea is not steam", []string{"Steam iron"}, ""},
		{"plural", []string{"2 Lattes"}, "food"},

		{"most items win", []string{"雨傘", "鮮奶", "吐司"}, "food"},
		{"first item wins a tie", []string{"雨傘", "鮮奶"}, "shopping"},
		{"none", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := itemsCategory(tc.items); got != tc.want {
				t.Errorf("itemsCategory(%q) = %q, want %q", tc.items, got, tc.want)
			}
		})
	}
}

// "S" once matched "snack" and "GRAY" matched "grab".
func TestMatchExpenseCategoryWithRules_IgnoresSizesAndColours(t *testing.T) {
	cats := []model.Category{
		{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food", Aliases: datatypes.JSON(`["snack","makan"]`)},
		{ID: testutil.UUID(2), Type: model.TypeExpense, Name: "transport", Aliases: datatypes.JSON(`["grab","mrt"]`)},
		{ID: testutil.UUID(3), Type: model.TypeExpense, Name: "shopping"},
		{ID: testutil.UUID(4), Type: model.TypeExpense, Name: "other expense"},
	}
	got := MatchExpenseCategoryWithRules(ExpenseCategorizeInput{
		Merchant: "迪卡儂運動有限公司新竹營業所",
		Items:    []string{"CN SHAKER S 500ML GRAY 500 ML"},
	}, cats, nil)
	if got == nil || got.Name != "shopping" {
		t.Fatalf("got %+v, want shopping", got)
	}
}
