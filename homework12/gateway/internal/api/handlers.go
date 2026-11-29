package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "gateway/ledger/v1"
)

// LedgerGateway — вызовы Ledger, которые нужны HTTP-слою.
type LedgerGateway interface {
	AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error)
	ListTransactions(ctx context.Context) (*ledgerv1.ListTransactionsResponse, error)
	SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error)
	ListBudgets(ctx context.Context) (*ledgerv1.ListBudgetsResponse, error)
	GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error)
}

// API вызывает Ledger по gRPC и не обращается к базе напрямую.
type API struct {
	ledger LedgerGateway
}

// New передаёт gRPC-клиент в HTTP-обработчики.
func New(ledger LedgerGateway) *API {
	return &API{ledger: ledger}
}

// Register подключает проверку живости и маршруты бюджетов, транзакций и отчёта.
func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /ping", handlePing)
	mux.HandleFunc("/api/transactions", a.handleTransactions)
	mux.HandleFunc("/api/transactions/bulk", a.handleBulkTransactions)
	mux.HandleFunc("/api/budgets", a.handleBudgets)
	mux.HandleFunc("/api/reports/summary", a.handleReport)
	mux.HandleFunc("/", a.handleNotFound)
}

func handlePing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("pong"))
}

func (a *API) handleTransactions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.createTransaction(w, r)
	case http.MethodGet:
		a.listTransactions(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) handleBudgets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.createBudget(w, r)
	case http.MethodGet:
		a.listBudgets(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) handleNotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}

func (a *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	protoReq, err := req.ToProto()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	stored, err := a.ledger.AddTransaction(r.Context(), protoReq)
	if err != nil {
		writeAPIError(w, err, "не удалось сохранить транзакцию")
		return
	}

	writeJSON(w, http.StatusCreated, TransactionToResponse(stored))
}

func (a *API) listTransactions(w http.ResponseWriter, r *http.Request) {
	resp, err := a.ledger.ListTransactions(r.Context())
	if err != nil {
		writeAPIError(w, err, "не удалось получить транзакции")
		return
	}
	response := make([]TransactionResponse, 0, len(resp.GetTransactions()))
	for _, tx := range resp.GetTransactions() {
		response = append(response, TransactionToResponse(tx))
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	stored, err := a.ledger.SetBudget(r.Context(), req.ToProto())
	if err != nil {
		writeAPIError(w, err, "не удалось сохранить бюджет")
		return
	}

	writeJSON(w, http.StatusCreated, BudgetToResponse(stored))
}

func (a *API) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := a.ledger.ListBudgets(r.Context())
	if err != nil {
		writeAPIError(w, err, "не удалось получить бюджеты")
		return
	}
	response := make([]BudgetResponse, 0, len(resp.GetBudgets()))
	for _, budget := range resp.GetBudgets() {
		response = append(response, BudgetToResponse(budget))
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	from, err := time.Parse("2006-01-02", r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "from must be YYYY-MM-DD")
		return
	}
	to, err := time.Parse("2006-01-02", r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "to must be YYYY-MM-DD")
		return
	}
	if to.Before(from) {
		writeError(w, http.StatusBadRequest, "to is before from")
		return
	}

	resp, err := a.ledger.GetReportSummary(r.Context(), &ledgerv1.ReportSummaryRequest{
		From: from.Format("2006-01-02"),
		To:   to.Format("2006-01-02"),
	})
	if err != nil {
		writeAPIError(w, err, "не удалось построить отчёт")
		return
	}
	summary := resp.GetTotals()
	if summary == nil {
		summary = map[string]float64{}
	}
	writeJSON(w, http.StatusOK, summary)
}

func writeAPIError(w http.ResponseWriter, err error, message string) {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.InvalidArgument:
			text := st.Message()
			if text == "" {
				text = "invalid argument"
			}
			writeError(w, http.StatusBadRequest, text)
			return
		case codes.FailedPrecondition, codes.Aborted:
			writeError(w, http.StatusConflict, "budget exceeded")
			return
		case codes.DeadlineExceeded, codes.Canceled:
			writeError(w, http.StatusGatewayTimeout, "request timeout")
			return
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeError(w, http.StatusGatewayTimeout, "request timeout")
		return
	}
	log.Printf("%s: %v", message, err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
