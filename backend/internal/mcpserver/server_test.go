package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

var (
	owner  = uuid.New()
	foodID = uuid.New()
)

// fakeApp stands in for the app's services and fails the test when asked about another user.
type fakeApp struct {
	t     *testing.T
	err   error
	items []dto.TransactionItem
	calls atomic.Int32
}

func (f *fakeApp) check(userID uuid.UUID) error {
	f.t.Helper()
	if userID != owner {
		f.t.Errorf("asked for user %s", userID)
	}
	f.calls.Add(1)
	return f.err
}

func (f *fakeApp) ListMonthly(_ context.Context, userID uuid.UUID, _, _ int) (*dto.MonthlyTransactionsResponse, error) {
	if err := f.check(userID); err != nil {
		return nil, err
	}
	return &dto.MonthlyTransactionsResponse{
		Summary: dto.MonthlySummary{Year: 2026, Month: 12},
		Days:    []dto.DailyTransactionGroup{{Items: f.items}},
	}, nil
}

func (f *fakeApp) Search(_ context.Context, userID uuid.UUID, _ string, _ *model.TransactionType, _ *uuid.UUID, _ int) (*dto.SearchTransactionsResponse, error) {
	return &dto.SearchTransactionsResponse{Items: f.items}, f.check(userID)
}

func (f *fakeApp) GetAnalytics(_ context.Context, userID uuid.UUID, year, month int) (*dto.AnalyticsResponse, error) {
	return &dto.AnalyticsResponse{Year: year, Month: month}, f.check(userID)
}

func (f *fakeApp) GetTrends(_ context.Context, userID uuid.UUID, _ int) (*dto.MonthlyTrendsResponse, error) {
	return &dto.MonthlyTrendsResponse{}, f.check(userID)
}

func (f *fakeApp) GetStatus(_ context.Context, userID uuid.UUID, year, month int) (*dto.BudgetStatusResponse, error) {
	return &dto.BudgetStatusResponse{Year: year, Month: month}, f.check(userID)
}

type fakeRecurring struct{ *fakeApp }

func (f fakeRecurring) List(_ context.Context, userID uuid.UUID) ([]dto.RecurringTransactionItem, error) {
	return nil, f.check(userID)
}

type fakeCategories struct{}

func (fakeCategories) ListForUser(_ context.Context, _ uuid.UUID, txType *model.TransactionType) ([]model.Category, error) {
	all := []model.Category{
		{ID: foodID, Name: "food", Type: model.TypeExpense},
		{ID: uuid.New(), Name: "gift", Type: model.TypeExpense},
		{ID: uuid.New(), Name: "gift", Type: model.TypeIncome},
	}
	var out []model.Category
	for _, c := range all {
		if txType == nil || c.Type == *txType {
			out = append(out, c)
		}
	}
	return out, nil
}

type fakeLedgers struct{}

func (fakeLedgers) List(context.Context, uuid.UUID) (*dto.LedgerListResponse, error) {
	return &dto.LedgerListResponse{Ledgers: []dto.LedgerItem{
		{DisplayName: "Old", CurrencyCode: "USD"},
		{DisplayName: "Home", CurrencyCode: "TWD", Active: true},
	}}, nil
}

func newTestServer(app *fakeApp) *Server {
	return New(Services{Transactions: app, Budgets: app, Recurring: fakeRecurring{app}, Categories: fakeCategories{}, Ledgers: fakeLedgers{}})
}

func post(s *Server, userID uuid.UUID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	s.ServeUser(userID, rec, req)
	return rec
}

type toolResult struct {
	Result struct {
		IsError           bool            `json:"isError"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Content           []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func callTool(t *testing.T, s *Server, name, args string) toolResult {
	t.Helper()
	rec := post(s, owner, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", name, rec.Code, rec.Body)
	}
	var out toolResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v: %s", name, err, rec.Body)
	}
	return out
}

func TestToolsAreReadOnlyAndTakeNoOwner(t *testing.T) {
	rec := post(newTestServer(&fakeApp{t: t}), owner, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	var out struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Annotations struct {
					ReadOnlyHint bool `json:"readOnlyHint"`
				} `json:"annotations"`
				InputSchema struct {
					Properties           map[string]any `json:"properties"`
					AdditionalProperties any            `json:"additionalProperties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	if len(out.Result.Tools) != 7 {
		t.Fatalf("got %d tools, want 7", len(out.Result.Tools))
	}
	for _, tool := range out.Result.Tools {
		if !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
		for name := range tool.InputSchema.Properties {
			if strings.Contains(name, "user") || strings.Contains(name, "ledger") || strings.HasSuffix(name, "id") {
				t.Errorf("%s accepts %q", tool.Name, name)
			}
		}
	}
}

func TestEveryToolAnswers(t *testing.T) {
	s := newTestServer(&fakeApp{t: t})
	for name, args := range map[string]string{
		"list_transactions":           `{"year":2026,"month":12,"type":"expense","category":"Food"}`,
		"search_transactions":         `{"query":"tea"}`,
		"get_monthly_analytics":       `{}`,
		"get_spending_trends":         `{"months":3}`,
		"get_budget_status":           `{}`,
		"list_recurring_transactions": `{}`,
		"list_categories":             `{}`,
	} {
		out := callTool(t, s, name, args)
		if out.Error != nil || out.Result.IsError {
			t.Errorf("%s failed: %+v", name, out)
			continue
		}
		if name != "list_categories" && !strings.Contains(string(out.Result.StructuredContent), `"currency":"TWD"`) ||
			name != "list_categories" && !strings.Contains(string(out.Result.StructuredContent), `"ledger":"Home"`) {
			t.Errorf("%s does not name the ledger: %s", name, out.Result.StructuredContent)
		}
	}
}

func TestListTransactionsFiltersAndCaps(t *testing.T) {
	app := &fakeApp{t: t}
	for range maxListedTransactions + 5 {
		app.items = append(app.items, dto.TransactionItem{Type: model.TypeExpense, CategoryID: &foodID, CategoryName: "food", Amount: 0.1, Date: "2026-12-01"})
	}
	app.items = append(app.items, dto.TransactionItem{Type: model.TypeIncome, Amount: 50, Date: "2026-12-02"})

	out := callTool(t, newTestServer(app), "list_transactions", `{"category":"food"}`)
	var got listTransactionsOutput
	if err := json.Unmarshal(out.Result.StructuredContent, &got); err != nil {
		t.Fatal(err)
	}
	if got.MatchingCount != 205 || len(got.Transactions) != maxListedTransactions || !got.Truncated {
		t.Errorf("count %d, listed %d, truncated %v", got.MatchingCount, len(got.Transactions), got.Truncated)
	}
	if got.TotalExpense != 20.5 || got.TotalIncome != 0 {
		t.Errorf("totals = %v, %v", got.TotalExpense, got.TotalIncome)
	}
}

func TestInvalidInputIsExplained(t *testing.T) {
	s := newTestServer(&fakeApp{t: t})
	for _, tt := range []struct{ tool, args, want string }{
		{"list_transactions", `{"month":13}`, "month must be"},
		{"list_transactions", `{"year":1}`, "year must be"},
		{"list_transactions", `{"type":"transfer"}`, "type must be"},
		{"list_transactions", `{"category":"nope"}`, "list_categories"},
		{"list_transactions", `{"category":"gift"}`, "more than one"},
		{"search_transactions", `{"query":" "}`, "query must be"},
		{"search_transactions", `{"query":"a","limit":51}`, "limit must be"},
		{"get_spending_trends", `{"months":13}`, "months must be"},
		{"list_transactions", `{"user_id":"` + uuid.NewString() + `"}`, "user_id"},
	} {
		out := callTool(t, s, tt.tool, tt.args)
		text := ""
		if out.Error != nil {
			text = out.Error.Message
		} else if out.Result.IsError && len(out.Result.Content) > 0 {
			text = out.Result.Content[0].Text
		}
		if !strings.Contains(text, tt.want) {
			t.Errorf("%s %s: got %q, want %q", tt.tool, tt.args, text, tt.want)
		}
	}
}

func TestInternalErrorsStayPrivate(t *testing.T) {
	s := newTestServer(&fakeApp{t: t, err: errors.New("pq: password of host db-1")})
	for _, name := range []string{"list_transactions", "get_budget_status", "list_recurring_transactions"} {
		rec := post(s, owner, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, name))
		if strings.Contains(rec.Body.String(), "pq:") || !strings.Contains(rec.Body.String(), "try again later") {
			t.Errorf("%s: %s", name, rec.Body)
		}
	}
}

func TestManyCallsInOneRequestAreCapped(t *testing.T) {
	app := &fakeApp{t: t}
	var calls []string
	for i := range 50 {
		calls = append(calls, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"get_spending_trends","arguments":{}}}`, i+1))
	}
	post(newTestServer(app), owner, "["+strings.Join(calls, ",")+"]")
	if calls := app.calls.Load(); calls != maxCallsPerRequest {
		t.Fatalf("%d calls went through, want %d", calls, maxCallsPerRequest)
	}
}

func TestOtherMethodsAndUnknownUser(t *testing.T) {
	s := newTestServer(&fakeApp{t: t})
	rec := httptest.NewRecorder()
	s.ServeUser(owner, rec, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", rec.Code)
	}
	if rec := post(s, uuid.Nil, `{}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("no user = %d", rec.Code)
	}
}

// TestOfficialClient goes through the whole handshake that a real assistant uses.
func TestOfficialClient(t *testing.T) {
	s := newTestServer(&fakeApp{t: t})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.ServeUser(owner, w, r)
	}))
	defer web.Close()

	ctx := t.Context()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	conn, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: web.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tools, err := conn.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 7 {
		t.Fatalf("ListTools = %v, %v", tools, err)
	}
	result, err := conn.CallTool(ctx, &mcp.CallToolParams{Name: "get_budget_status", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool = %+v, %v", result, err)
	}
}
