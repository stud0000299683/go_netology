package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "gateway/ledger/v1"
)

const maxCSVBytes = 2 << 20

// AuthGateway — вызовы Auth, которые нужны HTTP-слою.
type AuthGateway interface {
	Register(ctx context.Context, email, password string) (string, error)
	Login(ctx context.Context, email, password string) (string, error)
}

// LedgerGateway — вызовы Ledger, которые нужны HTTP-слою.
type LedgerGateway interface {
	AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error)
	ListTransactions(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error)
	SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error)
	ListBudgets(ctx context.Context) (*ledgerv1.ListBudgetsResponse, error)
	GetReport(ctx context.Context, req *ledgerv1.ReportRequest) (*ledgerv1.Report, error)
	ImportCSV(ctx context.Context, content []byte) (*ledgerv1.ImportSummary, error)
	ExportCSV(ctx context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error)
}

// API принимает HTTP и ходит в Auth и Ledger по gRPC.
type API struct {
	auth   AuthGateway
	ledger LedgerGateway
	secret string
}

// New передаёт клиентов и секрет JWT в обработчики.
func New(auth AuthGateway, ledger LedgerGateway, secret string) *API {
	return &API{auth: auth, ledger: ledger, secret: secret}
}

// Handler собирает маршруты и проверку JWT.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", handlePing)
	mux.HandleFunc("POST /api/auth/register", a.register)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/transactions", a.createTransaction)
	mux.HandleFunc("GET /api/transactions", a.listTransactions)
	mux.HandleFunc("POST /api/transactions/import", a.importCSV)
	mux.HandleFunc("GET /api/transactions/export", a.exportCSV)
	mux.HandleFunc("POST /api/budgets", a.createBudget)
	mux.HandleFunc("GET /api/budgets", a.listBudgets)
	mux.HandleFunc("GET /api/reports", a.report)
	mux.HandleFunc("/", handleNotFound)
	return RequireAuth(a.secret, mux)
}

func handlePing(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("pong"))
}

func handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "не найдено")
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req CredentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "неверный json")
		return
	}
	token, err := a.auth.Register(r.Context(), req.Email, req.Password)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, TokenResponse{Token: token})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req CredentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "неверный json")
		return
	}
	token, err := a.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, TokenResponse{Token: token})
}

func (a *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "неверный json")
		return
	}
	protoReq, err := req.ToProto()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	stored, err := a.ledger.AddTransaction(r.Context(), protoReq)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, TransactionToResponse(stored))
}

func (a *API) listTransactions(w http.ResponseWriter, r *http.Request) {
	from, to, err := optionalRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := a.ledger.ListTransactions(r.Context(), &ledgerv1.ListTransactionsRequest{From: from, To: to})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	items := make([]TransactionResponse, 0, len(resp.GetTransactions()))
	for _, tx := range resp.GetTransactions() {
		items = append(items, TransactionToResponse(tx))
	}
	writeJSON(w, http.StatusOK, items)
}

func (a *API) importCSV(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVBytes)
	content, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "файл слишком большой")
			return
		}
		writeError(w, http.StatusBadRequest, "не удалось прочитать файл")
		return
	}
	summary, err := a.ledger.ImportCSV(r.Context(), content)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, SummaryToResponse(summary))
}

func (a *API) exportCSV(w http.ResponseWriter, r *http.Request) {
	from, to, err := optionalRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := a.ledger.ExportCSV(r.Context(), &ledgerv1.ExportCSVRequest{From: from, To: to})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=transactions.csv")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp.GetContent())
}

func (a *API) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "неверный json")
		return
	}
	stored, err := a.ledger.SetBudget(r.Context(), req.ToProto())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, BudgetToResponse(stored))
}

func (a *API) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := a.ledger.ListBudgets(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	items := make([]BudgetResponse, 0, len(resp.GetBudgets()))
	for _, budget := range resp.GetBudgets() {
		items = append(items, BudgetToResponse(budget))
	}
	writeJSON(w, http.StatusOK, items)
}

func (a *API) report(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if err := checkDate(from); err != nil {
		writeError(w, http.StatusBadRequest, "from должен быть в формате YYYY-MM-DD")
		return
	}
	if err := checkDate(to); err != nil {
		writeError(w, http.StatusBadRequest, "to должен быть в формате YYYY-MM-DD")
		return
	}
	if to < from {
		writeError(w, http.StatusBadRequest, "дата to раньше from")
		return
	}
	resp, err := a.ledger.GetReport(r.Context(), &ledgerv1.ReportRequest{From: from, To: to})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ReportToResponse(resp))
}

func optionalRange(r *http.Request) (string, string, error) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" && to == "" {
		return "", "", nil
	}
	if err := checkDate(from); err != nil {
		return "", "", errors.New("from должен быть в формате YYYY-MM-DD")
	}
	if err := checkDate(to); err != nil {
		return "", "", errors.New("to должен быть в формате YYYY-MM-DD")
	}
	if to < from {
		return "", "", errors.New("дата to раньше from")
	}
	return from, to, nil
}

func writeAPIError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeError(w, http.StatusGatewayTimeout, "превышено время запроса")
		return
	}
	st, ok := status.FromError(err)
	if !ok {
		log.Printf("ошибка api: %v", err)
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка")
		return
	}
	switch st.Code() {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, messageOr(st.Message(), "неверные данные"))
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, messageOr(st.Message(), "нужна авторизация"))
	case codes.AlreadyExists, codes.FailedPrecondition:
		writeError(w, http.StatusConflict, messageOr(st.Message(), "конфликт"))
	case codes.DeadlineExceeded, codes.Canceled:
		writeError(w, http.StatusGatewayTimeout, "превышено время запроса")
	default:
		log.Printf("ошибка grpc: %v", err)
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка")
	}
}

func messageOr(text, fallback string) string {
	if text == "" {
		return fallback
	}
	return text
}
