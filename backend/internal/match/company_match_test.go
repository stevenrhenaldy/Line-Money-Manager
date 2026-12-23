package match

import "testing"

// Names as they are printed on e-invoices.
func TestCompanyCategory(t *testing.T) {
	cases := map[string]string{
		"王品餐飲股份有限公司":             "food",
		"和德昌股份有限公司新店北新Ⅱ分公司":      "food",
		"統一超商股份有限公司新竹市第一五七分公司":   "shopping",
		"全家便利商店股份有限公司新竹縣第一三九分公司": "shopping",
		"交通部臺灣鐵路管理局餐旅服務總所臺北鐵路餐廳": "food",
		"新加坡商蝦皮娛樂電商有限公司台灣分公司":    "shopping",
		"全聯實業股份有限公司樹林八德分公司":      "shopping",
		"好市多股份有限公司新竹分公司":         "shopping",
		"尚隆加油站股份有限公司昇隆分公司":       "transport",
		"台灣中油股份有限公司油品行銷事業部":      "transport",
		"臺灣電力股份有限公司":             "bills",
		"中華電信股份有限公司":             "bills",
		"杏一醫療用品股份有限公司":           "health",
		"Netflix Pte. Ltd.":      "entertainment",
		// Only the company part counts, not the branch.
		"誠品生活股份有限公司台北捷運店": "shopping",
		"某某實業有限公司捷運中山店":   "",
		"花園汽車旅館有限公司":      "",
		"德燁國際有限公司":        "",
		"":                "",
	}
	for name, want := range cases {
		if got := companyCategory(name); got != want {
			t.Errorf("companyCategory(%q) = %q, want %q", name, got, want)
		}
	}
}
