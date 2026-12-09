package api

import (
	"errors"
	"time"

	ledgerv1 "gateway/ledger/v1"
)

const dateLayout = "2006-01-02"

// CredentialsRequest — тело регистрации и входа.
type CredentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// TokenResponse — JWT для заголовка Authorization.
type TokenResponse struct {
	Token string `json:"token"`
}

// CreateTransactionRequest — тело JSON для новой траты.
type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

// TransactionResponse — публичный вид траты.
type TransactionResponse struct {
	ID          int64   `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

// CreateBudgetRequest — тело JSON для бюджета.
type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

// BudgetResponse — публичный вид бюджета.
type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

// ImportErrorResponse — отказ одной строки CSV.
type ImportErrorResponse struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

// ImportSummaryResponse — итог загрузки CSV.
type ImportSummaryResponse struct {
	Accepted int                   `json:"accepted"`
	Rejected int                   `json:"rejected"`
	Errors   []ImportErrorResponse `json:"errors"`
}

// CategoryReportResponse — строка отчёта.
type CategoryReportResponse struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Limit    float64 `json:"limit"`
	Percent  float64 `json:"percent"`
}

// ReportResponse — сводка за период.
type ReportResponse struct {
	From       string                   `json:"from"`
	To         string                   `json:"to"`
	Total      float64                  `json:"total"`
	Categories []CategoryReportResponse `json:"categories"`
}

// ToProto проверяет дату и собирает gRPC-запрос.
func (r CreateTransactionRequest) ToProto() (*ledgerv1.CreateTransactionRequest, error) {
	if err := checkDate(r.Date); err != nil {
		return nil, err
	}
	return &ledgerv1.CreateTransactionRequest{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}, nil
}

// ToProto собирает gRPC-запрос бюджета.
func (r CreateBudgetRequest) ToProto() *ledgerv1.CreateBudgetRequest {
	return &ledgerv1.CreateBudgetRequest{Category: r.Category, Limit: r.Limit}
}

// TransactionToResponse переводит трату из gRPC в JSON.
func TransactionToResponse(tx *ledgerv1.Transaction) TransactionResponse {
	if tx == nil {
		return TransactionResponse{}
	}
	return TransactionResponse{
		ID:          tx.GetId(),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate(),
	}
}

// BudgetToResponse переводит бюджет из gRPC в JSON.
func BudgetToResponse(b *ledgerv1.Budget) BudgetResponse {
	if b == nil {
		return BudgetResponse{}
	}
	return BudgetResponse{Category: b.GetCategory(), Limit: b.GetLimit()}
}

// ReportToResponse переводит отчёт из gRPC в JSON.
func ReportToResponse(report *ledgerv1.Report) ReportResponse {
	resp := ReportResponse{
		From:       report.GetFrom(),
		To:         report.GetTo(),
		Total:      report.GetTotal(),
		Categories: make([]CategoryReportResponse, 0, len(report.GetCategories())),
	}
	for _, item := range report.GetCategories() {
		resp.Categories = append(resp.Categories, CategoryReportResponse{
			Category: item.GetCategory(),
			Spent:    item.GetSpent(),
			Limit:    item.GetLimit(),
			Percent:  item.GetPercent(),
		})
	}
	return resp
}

// SummaryToResponse переводит итог импорта в JSON.
func SummaryToResponse(summary *ledgerv1.ImportSummary) ImportSummaryResponse {
	resp := ImportSummaryResponse{
		Accepted: int(summary.GetAccepted()),
		Rejected: int(summary.GetRejected()),
		Errors:   make([]ImportErrorResponse, 0, len(summary.GetErrors())),
	}
	for _, item := range summary.GetErrors() {
		resp.Errors = append(resp.Errors, ImportErrorResponse{
			Line:  int(item.GetLine()),
			Error: item.GetError(),
		})
	}
	return resp
}

func checkDate(raw string) error {
	if raw == "" {
		return errors.New("нужна дата в формате YYYY-MM-DD")
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return errors.New("дата должна быть в формате YYYY-MM-DD")
	}
	return nil
}
