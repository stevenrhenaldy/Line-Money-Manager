package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"gorm.io/datatypes"
)

type fakeTxSearcher struct {
	results []model.Transaction
	err     error

	called     bool
	userID     uuid.UUID
	ledgerID   uuid.UUID
	query      string
	txType     *model.TransactionType
	categoryID *uuid.UUID
	limit      int
}

func (f *fakeTxSearcher) SearchCompleted(
	_ context.Context,
	userID, ledgerID uuid.UUID,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
	limit int,
) ([]model.Transaction, error) {
	f.called = true
	f.userID = userID
	f.ledgerID = ledgerID
	f.query = query
	f.txType = txType
	f.categoryID = categoryID
	f.limit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.results, nil
}

func TestSearchService_EnsureIndex(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	var authHeaders []string
	var settingsBody map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/indexes":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode /indexes body: %v", err)
			}
			if body["uid"] != "transactions" || body["primaryKey"] != "id" {
				t.Fatalf("unexpected /indexes payload: %+v", body)
			}
			// Simulate index already exists on 409; EnsureIndex should ignore 409.
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"index_already_exists"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/indexes/transactions/settings":
			if err := json.NewDecoder(r.Body).Decode(&settingsBody); err != nil {
				t.Fatalf("decode settings body: %v", err)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":1}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	svc := NewSearchService(&config.Config{
		MeiliHost:      srv.URL,
		MeiliMasterKey: "secret-master-key",
	}, nil)

	if err := svc.EnsureIndex(context.Background()); err != nil {
		t.Fatalf("EnsureIndex failed: %v", err)
	}

	wantCalls := []string{"POST /indexes", "PATCH /indexes/transactions/settings"}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("unexpected calls: got %v, want %v", calls, wantCalls)
	}
	for i, h := range authHeaders {
		if h != "Bearer secret-master-key" {
			t.Fatalf("call %d missing master key auth header, got %q", i, h)
		}
	}

	wantSearchable := []string{"note", "category_name", "category_aliases"}
	wantFilterable := []string{"user_id", "ledger_id", "type", "category_id", "date"}
	wantSortable := []string{"date", "amount", "id"}
	if !reflect.DeepEqual(settingsBody["searchableAttributes"], wantSearchable) {
		t.Fatalf("searchableAttributes = %v, want %v", settingsBody["searchableAttributes"], wantSearchable)
	}
	if !reflect.DeepEqual(settingsBody["filterableAttributes"], wantFilterable) {
		t.Fatalf("filterableAttributes = %v, want %v", settingsBody["filterableAttributes"], wantFilterable)
	}
	if !reflect.DeepEqual(settingsBody["sortableAttributes"], wantSortable) {
		t.Fatalf("sortableAttributes = %v, want %v", settingsBody["sortableAttributes"], wantSortable)
	}
}

func TestSearchService_IndexTransaction(t *testing.T) {
	var gotAuth string
	var gotDocs []searchDoc

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/indexes/transactions/documents" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotDocs); err != nil {
			t.Fatalf("decode docs: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"taskUid":2}`))
	}))
	defer srv.Close()

	svc := NewSearchService(&config.Config{
		MeiliHost:      srv.URL,
		MeiliMasterKey: "my-key",
	}, nil)

	// Nil-safe checks
	if err := svc.IndexTransaction(context.Background(), nil); err != nil {
		t.Fatalf("IndexTransaction(nil) returned error: %v", err)
	}
	svc.IndexTransactionAsync(nil)

	catID := testutil.UUID(9)
	txDate := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	tx := &model.Transaction{
		ID:         testutil.UUID(42),
		UserID:     testutil.UUID(7),
		Type:       model.TypeExpense,
		CategoryID: &catID,
		Category: &model.Category{
			ID:      catID,
			Name:    "Coffee",
			Aliases: datatypes.JSON(`["cafe","latte"]`),
		},
		Amount: 125.5,
		Date:   &txDate,
		Note:   "oat latte",
		Step:   model.StepCompleteQuick,
	}

	if err := svc.IndexTransaction(context.Background(), tx); err != nil {
		t.Fatalf("IndexTransaction failed: %v", err)
	}

	if gotAuth != "Bearer my-key" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer my-key")
	}
	if len(gotDocs) != 1 {
		t.Fatalf("expected 1 indexed doc, got %d", len(gotDocs))
	}
	doc := gotDocs[0]
	if doc.ID != testutil.UUID(42) || doc.UserID != testutil.UUID(7) || doc.Type != model.TypeExpense || doc.CategoryID != testutil.UUID(9) ||
		doc.CategoryName != "Coffee" || !reflect.DeepEqual(doc.CategoryAliases, []string{"cafe", "latte"}) ||
		doc.Amount != 125.5 || doc.Date != "2026-03-15" || doc.Note != "oat latte" {
		t.Fatalf("unexpected doc payload: %+v", doc)
	}
}

func TestSearchService_Search(t *testing.T) {
	var gotReq meiliSearchRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/indexes/transactions/search" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("decode search request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"hits": [
				{
					"id": "00000000-0000-0000-0000-000000000065",
					"user_id": "00000000-0000-0000-0000-000000000037",
					"type": 2,
					"category_id": "00000000-0000-0000-0000-00000000000c",
					"category_name": "Food",
					"category_aliases": ["lunch"],
					"amount": 180.5,
					"date": "2026-04-01",
					"note": "beef noodles"
				}
			],
			"estimatedTotalHits": 1
		}`))
	}))
	defer srv.Close()

	svc := NewSearchService(&config.Config{
		MeiliHost: srv.URL,
	}, nil)

	user := &model.User{
		ID:             testutil.UUID(55),
		ActiveLedgerID: ptrUUID(testutil.UUID(9)),
		Currency: &model.Currency{
			Code:     "TWD",
			Symbol:   "NT$",
			Decimals: 0,
		},
	}
	txType := model.TypeExpense
	catID := testutil.UUID(12)

	res, err := svc.Search(context.Background(), user, " noodles ", &txType, &catID, 25)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	wantFilters := []string{
		fmt.Sprintf(`user_id = "%s"`, testutil.UUID(55)),
		fmt.Sprintf(`ledger_id = "%s"`, testutil.UUID(9)),
		"type = 2",
		fmt.Sprintf(`category_id = "%s"`, testutil.UUID(12)),
	}
	if !reflect.DeepEqual(gotReq.Filter, wantFilters) {
		t.Fatalf("filters = %v, want %v", gotReq.Filter, wantFilters)
	}
	if gotReq.Q != "noodles" || gotReq.Limit != 25 || !reflect.DeepEqual(gotReq.Sort, []string{"date:desc", "id:desc"}) {
		t.Fatalf("unexpected search request: %+v", gotReq)
	}
	if res.Engine != "meilisearch" || res.Query != "noodles" || res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("unexpected search response: %+v", res)
	}
	item := res.Items[0]
	if item.ID != testutil.UUID(101) || item.CategoryID == nil || *item.CategoryID != testutil.UUID(12) ||
		item.CategoryName != "Food" || item.Amount != 180.5 || item.Date != "2026-04-01" ||
		item.Note != "beef noodles" || item.CurrencySymbol != "NT$" || item.CurrencyDecimals != 0 {
		t.Fatalf("unexpected mapped item: %+v", item)
	}
}

func TestSearchService_SearchFallbackPostgres(t *testing.T) {
	txDate := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)
	catID := testutil.UUID(3)
	fakeResults := []model.Transaction{
		{
			ID:         testutil.UUID(77),
			UserID:     testutil.UUID(10),
			Type:       model.TypeExpense,
			CategoryID: &catID,
			Category:   &model.Category{ID: catID, Name: "Transport"},
			Amount:     45.0,
			Date:       &txDate,
			Note:       "mrt",
		},
	}

	user := &model.User{
		ID:             testutil.UUID(10),
		ActiveLedgerID: ptrUUID(testutil.UUID(3)),
		Currency: &model.Currency{
			Code:     "USD",
			Symbol:   "$",
			Decimals: 2,
		},
	}

	t.Run("falls back to postgres when meilisearch returns 500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"internal error"}`))
		}))
		defer srv.Close()

		fakeRepo := &fakeTxSearcher{results: fakeResults}
		svc := NewSearchService(&config.Config{MeiliHost: srv.URL}, nil)
		svc.txRepo = fakeRepo

		res, err := svc.Search(context.Background(), user, "mrt", nil, nil, 0)
		if err != nil {
			t.Fatalf("Search fallback failed: %v", err)
		}
		if !fakeRepo.called || fakeRepo.userID != testutil.UUID(10) || fakeRepo.ledgerID != testutil.UUID(3) || fakeRepo.query != "mrt" || fakeRepo.limit != 50 {
			t.Fatalf("unexpected repo call: %+v", fakeRepo)
		}
		if res.Engine != "postgres" || res.Total != 1 || len(res.Items) != 1 {
			t.Fatalf("unexpected fallback response: %+v", res)
		}
		if res.Items[0].ID != testutil.UUID(77) || res.Items[0].CategoryName != "Transport" || res.Items[0].CurrencySymbol != "$" {
			t.Fatalf("unexpected fallback item: %+v", res.Items[0])
		}
	})

	t.Run("uses postgres directly when meilisearch is disabled", func(t *testing.T) {
		fakeRepo := &fakeTxSearcher{results: fakeResults}
		svc := NewSearchService(&config.Config{MeiliHost: ""}, nil)
		svc.txRepo = fakeRepo

		if svc.Enabled() {
			t.Fatalf("expected service to be disabled")
		}

		res, err := svc.Search(context.Background(), user, "mrt", nil, nil, 200)
		if err != nil {
			t.Fatalf("Search disabled fallback failed: %v", err)
		}
		if !fakeRepo.called || fakeRepo.limit != 100 {
			t.Fatalf("expected repo to be called with clamped limit 100, got %+v", fakeRepo)
		}
		if res.Engine != "postgres" || res.Total != 1 {
			t.Fatalf("unexpected response: %+v", res)
		}
	})
}

func TestSearchService_IndexBatchAsyncAndWait(t *testing.T) {
	var mu sync.Mutex
	var indexedCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/indexes/transactions/documents" {
			var docs []searchDoc
			if err := json.NewDecoder(r.Body).Decode(&docs); err != nil {
				t.Fatalf("decode docs: %v", err)
			}
			mu.Lock()
			indexedCount += len(docs)
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":1}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	svc := NewSearchService(&config.Config{MeiliHost: srv.URL}, nil)
	svc.IndexBatchAsync([]model.Transaction{
		{ID: testutil.UUID(1), UserID: testutil.UUID(1), Type: model.TypeExpense, Amount: 50, Note: "lunch"},
		{ID: testutil.UUID(2), UserID: testutil.UUID(1), Type: model.TypeExpense, Amount: 80, Note: "dinner"},
	})
	svc.Wait()

	mu.Lock()
	defer mu.Unlock()
	if indexedCount != 2 {
		t.Fatalf("indexedCount = %d, want 2", indexedCount)
	}
}
