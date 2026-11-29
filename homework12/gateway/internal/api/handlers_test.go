package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "gateway/ledger/v1"
)

func TestBudgetsAPI(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		mux := newMux(newFake())

		rec := perform(t, mux, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
		assertStatus(t, rec, http.StatusCreated)
		assertJSONContentType(t, rec)

		var created BudgetResponse
		decodeJSON(t, rec, &created)
		if created.Category != "еда" || created.Limit != 5000 {
			t.Fatalf("created budget = %+v", created)
		}

		listed := perform(t, mux, http.MethodGet, "/api/budgets", "")
		assertStatus(t, listed, http.StatusOK)
		assertJSONContentType(t, listed)

		var budgets []BudgetResponse
		decodeJSON(t, listed, &budgets)
		if len(budgets) != 1 || budgets[0].Category != "еда" || budgets[0].Limit != 5000 {
			t.Fatalf("budgets = %+v", budgets)
		}
	})

	t.Run("bad_json", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/budgets", `{`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "invalid json")
	})

	t.Run("non_positive_limit", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/budgets", `{"category":"еда","limit":0}`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		if got := errorMessage(t, rec); got == "" {
			t.Fatal("expected error message")
		}
	})
}

func TestTransactionsAPI(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		mux := newMux(newFake())

		budget := perform(t, mux, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
		assertStatus(t, budget, http.StatusCreated)

		body := `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`
		rec := perform(t, mux, http.MethodPost, "/api/transactions", body)
		assertStatus(t, rec, http.StatusCreated)
		assertJSONContentType(t, rec)

		var created TransactionResponse
		decodeJSON(t, rec, &created)
		if created.ID == 0 || created.Amount != 450 || created.Category != "еда" || created.Description != "ланч" || created.Date != "2025-09-10" {
			t.Fatalf("created transaction = %+v", created)
		}

		listed := perform(t, mux, http.MethodGet, "/api/transactions", "")
		assertStatus(t, listed, http.StatusOK)
		assertJSONContentType(t, listed)

		var transactions []TransactionResponse
		decodeJSON(t, listed, &transactions)
		if len(transactions) != 1 || transactions[0].ID != created.ID || transactions[0].Description != "ланч" {
			t.Fatalf("transactions = %+v", transactions)
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		mux := newMux(newFake())

		budget := perform(t, mux, http.MethodPost, "/api/budgets", `{"category":"еда","limit":500}`)
		assertStatus(t, budget, http.StatusCreated)
		first := perform(t, mux, http.MethodPost, "/api/transactions", `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`)
		assertStatus(t, first, http.StatusCreated)

		rec := perform(t, mux, http.MethodPost, "/api/transactions", `{"amount":100,"category":"еда","description":"ужин","date":"2025-09-11"}`)
		assertStatus(t, rec, http.StatusConflict)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "budget exceeded")

		listed := perform(t, mux, http.MethodGet, "/api/transactions", "")
		var transactions []TransactionResponse
		decodeJSON(t, listed, &transactions)
		if len(transactions) != 1 {
			t.Fatalf("transactions = %+v", transactions)
		}
	})

	t.Run("invalid_amount", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/transactions", `{"amount":0,"category":"еда","description":"пусто","date":"2025-09-10"}`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "transaction amount must be positive")
	})

	t.Run("bad_json", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/transactions", `not-json`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "invalid json")
	})

	t.Run("missing_date", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/transactions", `{"amount":450,"category":"еда","description":"ланч"}`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "transaction date is required")
	})

	t.Run("bad_date", func(t *testing.T) {
		rec := perform(t, newMux(newFake()), http.MethodPost, "/api/transactions", `{"amount":450,"category":"еда","description":"ланч","date":"10-09-2025"}`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONContentType(t, rec)
		assertErrorMessage(t, rec, "transaction date must be YYYY-MM-DD")
	})
}

func TestReportAPI(t *testing.T) {
	mux := newMux(newFake())

	budget := perform(t, mux, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
	assertStatus(t, budget, http.StatusCreated)
	created := perform(t, mux, http.MethodPost, "/api/transactions", `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`)
	assertStatus(t, created, http.StatusCreated)

	path := "/api/reports/summary?from=2025-09-01&to=2025-09-30"
	first := perform(t, mux, http.MethodGet, path, "")
	assertStatus(t, first, http.StatusOK)
	assertJSONContentType(t, first)
	second := perform(t, mux, http.MethodGet, path, "")
	assertStatus(t, second, http.StatusOK)

	var rows map[string]float64
	decodeJSON(t, second, &rows)
	if len(rows) != 1 || rows["еда"] != 450 {
		t.Fatalf("report = %+v", rows)
	}
}

func TestPing(t *testing.T) {
	mux := newMux(newFake())
	rec := perform(t, mux, http.MethodGet, "/ping", "")
	assertStatus(t, rec, http.StatusOK)
	if rec.Body.String() != "pong" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestRequestTimeout(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/reports/summary", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		writeAPIError(w, r.Context().Err(), "не удалось построить отчёт")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", nil)
	rec := httptest.NewRecorder()
	WithTimeout(20*time.Millisecond)(mux).ServeHTTP(rec, req)

	assertStatus(t, rec, http.StatusGatewayTimeout)
	assertJSONContentType(t, rec)
	assertErrorMessage(t, rec, "request timeout")
}

func TestGRPCStatusMapping(t *testing.T) {
	body := `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"invalid", status.Error(codes.InvalidArgument, "transaction amount must be positive"), http.StatusBadRequest, "transaction amount must be positive"},
		{"budget", status.Error(codes.FailedPrecondition, "budget exceeded"), http.StatusConflict, "budget exceeded"},
		{"aborted", status.Error(codes.Aborted, "budget exceeded"), http.StatusConflict, "budget exceeded"},
		{"deadline", status.Error(codes.DeadlineExceeded, "deadline exceeded"), http.StatusGatewayTimeout, "request timeout"},
		{"internal", status.Error(codes.Internal, "internal error"), http.StatusInternalServerError, "internal error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := perform(t, newMux(statusClient{err: tc.err}), http.MethodPost, "/api/transactions", body)
			assertStatus(t, rec, tc.status)
			assertErrorMessage(t, rec, tc.message)
		})
	}
}

func TestBulkImportAPI(t *testing.T) {
	mux := newMux(newFake())
	perform(t, mux, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)

	body := `[
		{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"},
		{"amount":0,"category":"еда","description":"пусто","date":"2025-09-10"},
		{"amount":10,"category":"еда","description":"дата","date":"вчера"}
	]`
	rec := perform(t, mux, http.MethodPost, "/api/transactions/bulk?workers=2", body)
	assertStatus(t, rec, http.StatusOK)
	assertJSONContentType(t, rec)

	var summary BulkImportResponse
	decodeJSON(t, rec, &summary)
	if summary.Accepted != 1 || summary.Rejected != 2 || len(summary.Errors) != 2 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.Errors[0].Index != 1 || summary.Errors[1].Index != 2 {
		t.Fatalf("errors = %+v", summary.Errors)
	}

	defaultWorkers := perform(t, mux, http.MethodPost, "/api/transactions/bulk", `[{"amount":10,"category":"транспорт","description":"автобус","date":"2025-09-11"}]`)
	assertStatus(t, defaultWorkers, http.StatusOK)

	badWorkers := perform(t, mux, http.MethodPost, "/api/transactions/bulk?workers=0", `[]`)
	assertStatus(t, badWorkers, http.StatusBadRequest)
	assertErrorMessage(t, badWorkers, "workers must be a positive integer")

	badJSON := perform(t, mux, http.MethodPost, "/api/transactions/bulk", `{`)
	assertStatus(t, badJSON, http.StatusBadRequest)
	assertErrorMessage(t, badJSON, "invalid json")

	method := perform(t, mux, http.MethodGet, "/api/transactions/bulk", "")
	assertStatus(t, method, http.StatusMethodNotAllowed)

	req := httptest.NewRequest(http.MethodPost, "/api/transactions/bulk", strings.NewReader(`[{"amount":10,"category":"еда","description":"x","date":"2025-09-10"}]`))
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctx))
	assertStatus(t, rec, http.StatusGatewayTimeout)
	assertErrorMessage(t, rec, "request timeout")
}

func TestRoutes(t *testing.T) {
	mux := newMux(newFake())

	missing := perform(t, mux, http.MethodGet, "/missing", "")
	assertStatus(t, missing, http.StatusNotFound)
	assertJSONContentType(t, missing)
	assertErrorMessage(t, missing, "not found")

	method := perform(t, mux, http.MethodPut, "/api/transactions", "")
	assertStatus(t, method, http.StatusMethodNotAllowed)
	assertJSONContentType(t, method)
	assertErrorMessage(t, method, "method not allowed")

	budgetMethod := perform(t, mux, http.MethodPut, "/api/budgets", "")
	assertStatus(t, budgetMethod, http.StatusMethodNotAllowed)
	assertJSONContentType(t, budgetMethod)
	assertErrorMessage(t, budgetMethod, "method not allowed")
}

func newMux(ledger LedgerGateway) *http.ServeMux {
	mux := http.NewServeMux()
	New(ledger).Register(mux)
	return mux
}

func perform(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	Logging(handler).ServeHTTP(rec, req)
	return rec
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, want, rec.Body.String())
	}
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	const want = "application/json; charset=utf-8"
	if got := rec.Header().Get("Content-Type"); got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}

func assertErrorMessage(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := errorMessage(t, rec); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Error string `json:"error"`
	}
	decodeJSON(t, rec, &payload)
	return payload.Error
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, dest any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
		t.Fatalf("decode json: %v, body = %s", err, rec.Body.String())
	}
}

// fake повторяет правила сервиса в памяти и отвечает кодами gRPC.
type fake struct {
	mu      sync.Mutex
	budgets map[string]float64
	txs     []*ledgerv1.Transaction
	nextID  int64
}

func newFake() *fake {
	return &fake{budgets: map[string]float64{}}
}

func (f *fake) SetBudget(_ context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	if req.GetLimit() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "budget limit must be positive")
	}
	if req.GetCategory() == "" {
		return nil, status.Error(codes.InvalidArgument, "budget category must not be empty")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.budgets[req.GetCategory()] = req.GetLimit()
	return &ledgerv1.Budget{Category: req.GetCategory(), Limit: req.GetLimit(), Period: req.GetPeriod()}, nil
}

func (f *fake) ListBudgets(context.Context) (*ledgerv1.ListBudgetsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	resp := &ledgerv1.ListBudgetsResponse{Budgets: make([]*ledgerv1.Budget, 0, len(f.budgets))}
	for category, limit := range f.budgets {
		resp.Budgets = append(resp.Budgets, &ledgerv1.Budget{Category: category, Limit: limit})
	}
	return resp, nil
}

func (f *fake) AddTransaction(_ context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	if req.GetAmount() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "transaction amount must be positive")
	}
	if req.GetCategory() == "" {
		return nil, status.Error(codes.InvalidArgument, "transaction category must not be empty")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if limit, ok := f.budgets[req.GetCategory()]; ok {
		var spent float64
		for _, item := range f.txs {
			if item.GetCategory() == req.GetCategory() {
				spent += item.GetAmount()
			}
		}
		if spent+req.GetAmount() > limit {
			return nil, status.Error(codes.FailedPrecondition, "budget exceeded")
		}
	}
	f.nextID++
	tx := &ledgerv1.Transaction{
		Id:          f.nextID,
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}
	f.txs = append(f.txs, tx)
	return tx, nil
}

func (f *fake) ListTransactions(context.Context) (*ledgerv1.ListTransactionsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	resp := &ledgerv1.ListTransactionsResponse{Transactions: make([]*ledgerv1.Transaction, len(f.txs))}
	copy(resp.Transactions, f.txs)
	return resp, nil
}

func (f *fake) GetReportSummary(_ context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	totals := map[string]float64{}
	for _, tx := range f.txs {
		if tx.GetDate() < req.GetFrom() || tx.GetDate() > req.GetTo() {
			continue
		}
		totals[tx.GetCategory()] += tx.GetAmount()
	}
	return &ledgerv1.ReportSummaryResponse{Totals: totals}, nil
}

type statusClient struct {
	err error
}

func (s statusClient) AddTransaction(context.Context, *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	return nil, s.err
}

func (s statusClient) ListTransactions(context.Context) (*ledgerv1.ListTransactionsResponse, error) {
	return nil, s.err
}

func (s statusClient) SetBudget(context.Context, *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	return nil, s.err
}

func (s statusClient) ListBudgets(context.Context) (*ledgerv1.ListBudgetsResponse, error) {
	return nil, s.err
}

func (s statusClient) GetReportSummary(context.Context, *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	return nil, s.err
}
