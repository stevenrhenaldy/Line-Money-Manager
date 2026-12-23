package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

func TestGroupForReview(t *testing.T) {
	expense := func(id, day int, amount float64, note string) model.Transaction {
		date := time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC)
		return model.Transaction{ID: testutil.UUID(id), Amount: amount, Note: note, Date: &date}
	}
	txs := []model.Transaction{
		expense(1, 20, 80, "華得來有限公司 - 商品"),
		expense(2, 19, 0.1, "大樹藥局股份有限公司台北分公司 - 商品"),
		expense(3, 18, 50, ""),
		expense(4, 17, 0.2, "大樹藥局股份有限公司新竹分公司"),
		expense(5, 16, 30, "Kept Shop - thing"),
	}

	groups := groupForReview(txs, map[string]bool{"kept shop": true})
	if len(groups) != 3 {
		t.Fatalf("expected 3 groups, got %+v", groups)
	}
	branches, single, unnamed := groups[0], groups[1], groups[2]
	if branches.Merchant != "大樹藥局股份有限公司" || len(branches.IDs) != 2 || branches.Total != 0.3 || branches.LastDate != "2026-12-19" {
		t.Errorf("branches should be one store: %+v", branches)
	}
	if single.Merchant != "華得來有限公司" || single.Total != 80 {
		t.Errorf("unexpected second store: %+v", single)
	}
	if unnamed.Merchant != "" || len(unnamed.IDs) != 1 || unnamed.IDs[0] != testutil.UUID(3) {
		t.Errorf("the expense without a store should come last: %+v", unnamed)
	}
}

func TestCommonStore(t *testing.T) {
	same := []model.Transaction{{Note: "Costco - milk"}, {Note: "costco - eggs"}}
	if got := commonStore(same); got != "Costco" {
		t.Errorf("commonStore = %q, want Costco", got)
	}
	if got := commonStore(append(same, model.Transaction{Note: "IKEA - lamp"})); got != "" {
		t.Errorf("different stores should have nothing in common, got %q", got)
	}
}

func TestLearnedCategory(t *testing.T) {
	rules := []match.MerchantRuleLookup{{MerchantKey: "costco", CategoryID: testutil.UUID(7)}}
	if got := learnedCategory(rules, "Costco"); got == nil || *got != testutil.UUID(7) {
		t.Errorf("learnedCategory = %v", got)
	}
	if got := learnedCategory(rules, "IKEA"); got != nil {
		t.Errorf("expected nothing learned, got %v", got)
	}
	if kept := storesKeptAsOther(rules, uuid.Nil); len(kept) != 0 {
		t.Errorf("no store was kept as other: %v", kept)
	}
}
