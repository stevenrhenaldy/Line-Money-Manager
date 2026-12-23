package textutil

import "testing"

func TestNormalizeMerchantKey(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantKey     string
		wantDisplay string
	}{
		{name: "empty", input: "   ", wantKey: "", wantDisplay: ""},
		{name: "too short", input: "A", wantKey: "", wantDisplay: ""},
		{name: "store name", input: "  7-Eleven   Taipei  ", wantKey: "7-eleven taipei", wantDisplay: "7-Eleven Taipei"},
		{name: "cjk store name", input: " 統一超商 ", wantKey: "統一超商", wantDisplay: "統一超商"},
		{name: "tax id valid", input: "TAX: 22555003 ", wantKey: "tax:22555003", wantDisplay: "tax:22555003"},
		{name: "tax id invalid length", input: "tax:1234", wantKey: "", wantDisplay: ""},
		{name: "tax id invalid chars", input: "tax:1234abcd", wantKey: "", wantDisplay: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k, d := NormalizeMerchantKey(tc.input)
			if k != tc.wantKey || d != tc.wantDisplay {
				t.Fatalf("NormalizeMerchantKey(%q) = (%q, %q), want (%q, %q)", tc.input, k, d, tc.wantKey, tc.wantDisplay)
			}
		})
	}
}

func TestExtractMerchantFromNote(t *testing.T) {
	tests := []struct {
		name string
		note string
		want string
	}{
		{name: "store with items and tag", note: "統一超商 - 拿鐵咖啡, 茶葉蛋 #breakfast", want: "統一超商"},
		{name: "store only", note: "台灣電力 #bills", want: "台灣電力"},
		{name: "invoice fallback ignored", note: "Invoice AB12345678", want: ""},
		{name: "receipt fallback ignored", note: "Receipt", want: ""},
		{name: "digits only ignored", note: "12345", want: ""},
		{name: "too short ignored", note: "X", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractMerchantFromNote(tc.note)
			if got != tc.want {
				t.Fatalf("ExtractMerchantFromNote(%q) = %q, want %q", tc.note, got, tc.want)
			}
		})
	}
}

func TestCompanyName(t *testing.T) {
	tests := map[string]string{
		"統一超商股份有限公司新竹市第一五七分公司": "統一超商股份有限公司",
		"華得來有限公司":         "華得來有限公司",
		"Starbucks Xinyi": "Starbucks Xinyi",
		"有限公司":            "有限公司",
		"":                "",
	}
	for in, want := range tests {
		if got := CompanyName(in); got != want {
			t.Errorf("CompanyName(%q) = %q, want %q", in, got, want)
		}
	}
}
