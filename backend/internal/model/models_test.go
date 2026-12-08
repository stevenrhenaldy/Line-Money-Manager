package model

import "testing"

func TestUserCurrencyComesFromActiveLedger(t *testing.T) {
	twd := &Currency{Code: "TWD", Symbol: "NT$", Decimals: 0}
	idr := &Currency{Code: "IDR", Symbol: "Rp", Decimals: 2}
	ledgerID := uint64(3)

	user := &User{Currency: twd, ActiveLedgerID: &ledgerID, ActiveLedger: &Ledger{ID: ledgerID, Currency: idr}}
	if user.CurrencyCode() != "IDR" || user.CurrencySymbol() != "Rp" || user.CurrencyDecimals() != 2 {
		t.Fatalf("got %s %s %d, want the active ledger's IDR", user.CurrencyCode(), user.CurrencySymbol(), user.CurrencyDecimals())
	}
	if user.LedgerID() != 3 {
		t.Fatalf("LedgerID = %d, want 3", user.LedgerID())
	}

	// A ledger without a currency (onboarding not finished) falls back to the user's choice.
	user.ActiveLedger.Currency = nil
	if user.CurrencyCode() != "TWD" {
		t.Fatalf("fallback currency = %s, want TWD", user.CurrencyCode())
	}

	var none *User
	if none.CurrencyCode() != "USD" || none.LedgerID() != 0 {
		t.Fatal("nil user should keep the old defaults")
	}
}

func TestLedgerDisplayName(t *testing.T) {
	cases := []struct {
		ledger *Ledger
		want   string
	}{
		{nil, ""},
		{&Ledger{}, ""},
		{&Ledger{Currency: &Currency{Code: "JPY"}}, "JPY"},
		{&Ledger{Name: "Japan trip", Currency: &Currency{Code: "JPY"}}, "Japan trip"},
	}
	for _, tc := range cases {
		if got := tc.ledger.DisplayName(); got != tc.want {
			t.Errorf("DisplayName(%+v) = %q, want %q", tc.ledger, got, tc.want)
		}
	}
}
