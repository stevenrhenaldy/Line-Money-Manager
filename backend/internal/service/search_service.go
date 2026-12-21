package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/safe"
)

const (
	meiliTransactionsIndex = "transactions"
	meiliBatchSize         = 500
	meiliAsyncTimeout      = 5 * time.Second
)

type transactionSearcher interface {
	SearchCompleted(ctx context.Context, userID, ledgerID uuid.UUID, query string, txType *model.TransactionType, categoryID *uuid.UUID, limit int) ([]model.Transaction, error)
}

type searchDoc struct {
	ID              uuid.UUID             `json:"id"`
	UserID          uuid.UUID             `json:"user_id"`
	LedgerID        uuid.UUID             `json:"ledger_id"`
	Type            model.TransactionType `json:"type"`
	CategoryID      uuid.UUID             `json:"category_id"`
	CategoryName    string                `json:"category_name"`
	CategoryAliases []string              `json:"category_aliases"`
	Amount          float64               `json:"amount"`
	Date            string                `json:"date"`
	Note            string                `json:"note"`
}

type meiliSearchRequest struct {
	Q      string   `json:"q"`
	Filter []string `json:"filter"`
	Limit  int      `json:"limit"`
	Sort   []string `json:"sort"`
}

type meiliSearchResponse struct {
	Hits               []searchDoc `json:"hits"`
	EstimatedTotalHits int         `json:"estimatedTotalHits"`
}

// SearchService manages Meilisearch transaction indexing and search with a PostgreSQL fallback.
type SearchService struct {
	host       string
	masterKey  string
	httpClient *http.Client
	txRepo     transactionSearcher
	sem        chan struct{}
	wg         sync.WaitGroup
}

func NewSearchService(cfg *config.Config, txRepo *repository.TransactionRepository) *SearchService {
	var host, masterKey string
	if cfg != nil {
		host = strings.TrimRight(strings.TrimSpace(cfg.MeiliHost), "/")
		masterKey = strings.TrimSpace(cfg.MeiliMasterKey)
	}

	var searcher transactionSearcher
	if txRepo != nil {
		searcher = txRepo
	}

	return &SearchService{
		host:       host,
		masterKey:  masterKey,
		httpClient: &http.Client{Timeout: meiliAsyncTimeout},
		txRepo:     searcher,
		sem:        make(chan struct{}, 32),
	}
}

func (s *SearchService) Wait() {
	if s == nil {
		return
	}
	s.wg.Wait()
}

func (s *SearchService) runAsync(fn func(ctx context.Context)) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer safe.Recover("meilisearch async")
		if s.sem != nil {
			s.sem <- struct{}{}
			defer func() { <-s.sem }()
		}
		ctx, cancel := context.WithTimeout(context.Background(), meiliAsyncTimeout)
		defer cancel()
		fn(ctx)
	}()
}

func (s *SearchService) Enabled() bool {
	return s != nil && s.host != ""
}

func (s *SearchService) Ping(ctx context.Context) error {
	if !s.Enabled() {
		return errors.New("meilisearch is not configured")
	}
	status, body, err := s.doJSON(ctx, http.MethodGet, "/health", nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("meilisearch health check failed: status=%d body=%s", status, string(body))
	}
	return nil
}

func (s *SearchService) EnsureIndex(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}

	createPayload := map[string]string{
		"uid":        meiliTransactionsIndex,
		"primaryKey": "id",
	}
	status, body, err := s.doJSON(ctx, http.MethodPost, "/indexes", createPayload)
	if err != nil {
		return err
	}
	if !isHTTPSuccess(status) && status != http.StatusConflict && !strings.Contains(string(body), "index_already_exists") {
		return fmt.Errorf("meilisearch create index failed: status=%d body=%s", status, string(body))
	}

	settingsPayload := map[string]any{
		"searchableAttributes": []string{"note", "category_name", "category_aliases"},
		"filterableAttributes": []string{"user_id", "ledger_id", "type", "category_id", "date"},
		"sortableAttributes":   []string{"date", "amount", "id"},
	}
	status, body, err = s.doJSON(ctx, http.MethodPatch, "/indexes/"+meiliTransactionsIndex+"/settings", settingsPayload)
	if err != nil {
		return err
	}
	if !isHTTPSuccess(status) {
		return fmt.Errorf("meilisearch update settings failed: status=%d body=%s", status, string(body))
	}
	return nil
}

func (s *SearchService) IndexTransaction(ctx context.Context, tx *model.Transaction) error {
	if !s.Enabled() || tx == nil {
		return nil
	}
	return s.indexDocs(ctx, []searchDoc{toSearchDoc(tx)})
}

func (s *SearchService) IndexTransactionAsync(tx *model.Transaction) {
	if !s.Enabled() || tx == nil {
		return
	}
	doc := toSearchDoc(tx)
	s.runAsync(func(ctx context.Context) {
		if err := s.indexDocs(ctx, []searchDoc{doc}); err != nil {
			slog.Warn("meilisearch index transaction failed", "tx_id", doc.ID, "err", err)
		}
	})
}

func (s *SearchService) IndexBatchAsync(txs []model.Transaction) {
	if !s.Enabled() || len(txs) == 0 {
		return
	}
	copied := make([]model.Transaction, len(txs))
	copy(copied, txs)
	s.runAsync(func(ctx context.Context) {
		if err := s.IndexBatch(ctx, copied); err != nil {
			slog.Warn("meilisearch index batch failed", "count", len(copied), "err", err)
		}
	})
}

func (s *SearchService) IndexBatch(ctx context.Context, txs []model.Transaction) error {
	if !s.Enabled() || len(txs) == 0 {
		return nil
	}
	for i := 0; i < len(txs); i += meiliBatchSize {
		end := i + meiliBatchSize
		if end > len(txs) {
			end = len(txs)
		}
		docs := make([]searchDoc, 0, end-i)
		for j := i; j < end; j++ {
			docs = append(docs, toSearchDoc(&txs[j]))
		}
		if err := s.indexDocs(ctx, docs); err != nil {
			return err
		}
	}
	return nil
}

func (s *SearchService) DeleteTransaction(ctx context.Context, txID uuid.UUID) error {
	if !s.Enabled() || txID == uuid.Nil {
		return nil
	}
	path := "/indexes/" + meiliTransactionsIndex + "/documents/" + txID.String()
	status, body, err := s.doJSON(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	if !isHTTPSuccess(status) && status != http.StatusNotFound {
		return fmt.Errorf("meilisearch delete transaction failed: status=%d body=%s", status, string(body))
	}
	return nil
}

func (s *SearchService) DeleteTransactionAsync(txID uuid.UUID) {
	if !s.Enabled() || txID == uuid.Nil {
		return
	}
	s.runAsync(func(ctx context.Context) {
		if err := s.DeleteTransaction(ctx, txID); err != nil {
			slog.Warn("meilisearch delete transaction failed", "tx_id", txID, "err", err)
		}
	})
}

func (s *SearchService) DeleteUserTransactionsAsync(userID uuid.UUID) {
	if !s.Enabled() || userID == uuid.Nil {
		return
	}
	s.runAsync(func(ctx context.Context) {
		payload := map[string]string{
			"filter": meiliEqual("user_id", userID.String()),
		}
		status, body, err := s.doJSON(ctx, http.MethodPost, "/indexes/"+meiliTransactionsIndex+"/documents/delete", payload)
		if err != nil {
			slog.Warn("meilisearch delete user transactions failed", "user_id", userID, "err", err)
			return
		}
		if !isHTTPSuccess(status) {
			slog.Warn("meilisearch delete user transactions failed", "user_id", userID, "status", status, "body", string(body))
		}
	})
}

func (s *SearchService) Search(
	ctx context.Context,
	user *model.User,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
	limit int,
) (*dto.SearchTransactionsResponse, error) {
	if user == nil {
		return nil, errors.New("user is required")
	}

	limit = normalizeSearchLimit(limit)
	trimmedQuery := strings.TrimSpace(query)
	symbol := user.CurrencySymbol()
	decimals := user.CurrencyDecimals()

	if s.Enabled() {
		resp, err := s.searchMeili(ctx, user.ID, user.LedgerID(), trimmedQuery, txType, categoryID, limit, symbol, decimals)
		if err == nil {
			return resp, nil
		}
		slog.Warn("meilisearch search failed, falling back to postgres", "user_id", user.ID, "err", err)
	}

	if s.txRepo == nil {
		return nil, errors.New("transaction repository is unavailable")
	}

	txs, err := s.txRepo.SearchCompleted(ctx, user.ID, user.LedgerID(), trimmedQuery, txType, categoryID, limit)
	if err != nil {
		return nil, err
	}

	items := make([]dto.TransactionItem, 0, len(txs))
	for _, tx := range txs {
		dateStr := ""
		if tx.Date != nil {
			dateStr = tx.Date.Format("2006-01-02")
		}
		catName := ""
		if tx.Category != nil {
			catName = tx.Category.Name
		}
		items = append(items, dto.TransactionItem{
			ID:               tx.ID,
			Type:             tx.Type,
			CategoryID:       tx.CategoryID,
			CategoryName:     catName,
			Amount:           round2(tx.Amount),
			Date:             dateStr,
			Note:             tx.Note,
			CurrencySymbol:   symbol,
			CurrencyDecimals: decimals,
		})
	}

	return &dto.SearchTransactionsResponse{
		Engine: "postgres",
		Query:  trimmedQuery,
		Total:  len(items),
		Items:  items,
	}, nil
}

func (s *SearchService) searchMeili(
	ctx context.Context,
	userID, ledgerID uuid.UUID,
	query string,
	txType *model.TransactionType,
	categoryID *uuid.UUID,
	limit int,
	symbol string,
	decimals int,
) (*dto.SearchTransactionsResponse, error) {
	filters := []string{meiliEqual("user_id", userID.String()), meiliEqual("ledger_id", ledgerID.String())}
	if txType != nil {
		filters = append(filters, fmt.Sprintf("type = %d", *txType))
	}
	if categoryID != nil {
		filters = append(filters, meiliEqual("category_id", categoryID.String()))
	}

	reqBody := meiliSearchRequest{
		Q:      query,
		Filter: filters,
		Limit:  limit,
		Sort:   []string{"date:desc", "id:desc"},
	}

	status, body, err := s.doJSON(ctx, http.MethodPost, "/indexes/"+meiliTransactionsIndex+"/search", reqBody)
	if err != nil {
		return nil, err
	}
	if !isHTTPSuccess(status) {
		return nil, fmt.Errorf("meilisearch search status=%d body=%s", status, string(body))
	}

	var meiliResp meiliSearchResponse
	if err := json.Unmarshal(body, &meiliResp); err != nil {
		return nil, fmt.Errorf("decode meilisearch search response: %w", err)
	}

	items := make([]dto.TransactionItem, 0, len(meiliResp.Hits))
	for _, hit := range meiliResp.Hits {
		var catID *uuid.UUID
		if hit.CategoryID != uuid.Nil {
			id := hit.CategoryID
			catID = &id
		}
		items = append(items, dto.TransactionItem{
			ID:               hit.ID,
			Type:             hit.Type,
			CategoryID:       catID,
			CategoryName:     hit.CategoryName,
			Amount:           round2(hit.Amount),
			Date:             hit.Date,
			Note:             hit.Note,
			CurrencySymbol:   symbol,
			CurrencyDecimals: decimals,
		})
	}

	total := meiliResp.EstimatedTotalHits
	if total == 0 && len(items) > 0 {
		total = len(items)
	}

	return &dto.SearchTransactionsResponse{
		Engine: "meilisearch",
		Query:  query,
		Total:  total,
		Items:  items,
	}, nil
}

// meiliEqual builds a Meilisearch filter clause comparing an attribute to a quoted
// string value. UUIDs contain hyphens, so they must be quoted.
func meiliEqual(attr, value string) string {
	return attr + ` = "` + strings.ReplaceAll(value, `"`, `\"`) + `"`
}

// ResetIndex deletes every document in the transactions index. Used before a full
// reindex so documents written with the old integer ids do not linger.
func (s *SearchService) ResetIndex(ctx context.Context) error {
	if !s.Enabled() {
		return nil
	}
	status, body, err := s.doJSON(ctx, http.MethodDelete, "/indexes/"+meiliTransactionsIndex+"/documents", nil)
	if err != nil {
		return err
	}
	if !isHTTPSuccess(status) && status != http.StatusNotFound {
		return fmt.Errorf("meilisearch clear documents failed: status=%d body=%s", status, string(body))
	}
	return nil
}

func (s *SearchService) indexDocs(ctx context.Context, docs []searchDoc) error {
	status, body, err := s.doJSON(ctx, http.MethodPost, "/indexes/"+meiliTransactionsIndex+"/documents", docs)
	if err != nil {
		return err
	}
	if !isHTTPSuccess(status) {
		return fmt.Errorf("meilisearch index documents failed: status=%d body=%s", status, string(body))
	}
	return nil
}

func (s *SearchService) doJSON(ctx context.Context, method, path string, payload any) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, s.host+path, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.masterKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.masterKey)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, respBody, nil
}

func toSearchDoc(tx *model.Transaction) searchDoc {
	var catID uuid.UUID
	if tx.CategoryID != nil {
		catID = *tx.CategoryID
	}

	var catName string
	aliases := []string{}
	if tx.Category != nil {
		catName = tx.Category.Name
		if len(tx.Category.Aliases) > 0 {
			var parsed []string
			if err := json.Unmarshal(tx.Category.Aliases, &parsed); err == nil && parsed != nil {
				aliases = parsed
			}
		}
	}

	var dateStr string
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006-01-02")
	}

	return searchDoc{
		ID:              tx.ID,
		UserID:          tx.UserID,
		LedgerID:        tx.LedgerID,
		Type:            tx.Type,
		CategoryID:      catID,
		CategoryName:    catName,
		CategoryAliases: aliases,
		Amount:          round2(tx.Amount),
		Date:            dateStr,
		Note:            tx.Note,
	}
}

func normalizeSearchLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func isHTTPSuccess(status int) bool {
	return status >= 200 && status < 300
}
