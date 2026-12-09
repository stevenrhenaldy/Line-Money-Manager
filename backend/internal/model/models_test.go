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

func TestUserForLineUsesLineLedger(t *testing.T) {
	twd := &Ledger{ID: 1, Currency: &Currency{Code: "TWD", Symbol: "NT$"}}
	idr := &Ledger{ID: 2, Name: "Bali", Currency: &Currency{Code: "IDR", Symbol: "Rp"}}
	u := &User{ID: 7, ActiveLedgerID: &twd.ID, ActiveLedger: twd, LineLedgerID: &idr.ID, LineLedger: idr}

	line := u.ForLine()
	if line.LedgerID() != 2 || line.CurrencySymbol() != "Rp" {
		t.Fatalf("LINE view = ledger %d %q, want 2 Rp", line.LedgerID(), line.CurrencySymbol())
	}
	if u.LedgerID() != 1 || u.CurrencySymbol() != "NT$" {
		t.Fatal("ForLine must not change the original user")
	}

	noLine := &User{ID: 8, ActiveLedgerID: &twd.ID, ActiveLedger: twd}
	if noLine.ForLine() != noLine || noLine.LineLedgerIDOrActive() != 1 {
		t.Fatal("without a LINE ledger, LINE chat follows the active ledger")
	}
}

func TestHideCentsOverridesCurrencyDecimals(t *testing.T) {
	usd := &Currency{Code: "USD", Symbol: "$", Decimals: 2}
	ledger := &Ledger{ID: 1, Currency: usd}
	u := &User{ID: 7, ActiveLedgerID: &ledger.ID, ActiveLedger: ledger}
	if u.CurrencyDecimals() != 2 || ledger.ShownDecimals() != 2 {
		t.Fatal("cents shown by default for a currency with cents")
	}
	ledger.HideCents = true
	if u.CurrencyDecimals() != 0 || ledger.ShownDecimals() != 0 {
		t.Fatal("hiding cents must show whole units")
	}
	if (*Ledger)(nil).ShownDecimals() != 2 {
		t.Fatal("no ledger falls back to 2 decimals")
	}
}
