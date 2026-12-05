package api

import (
	"errors"
	"time"

	ledgerv1 "gateway/ledger/v1"
)

// CreateTransactionRequest — тело JSON для создания расхода.
type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

// TransactionResponse — публичный JSON-вид расхода.
type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

// CreateBudgetRequest — тело JSON для создания или обновления бюджета.
type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

// BudgetResponse — публичный JSON-вид бюджета.
type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period,omitempty"`
}

// BulkImportResponse — сводка пакетного импорта.
type BulkImportResponse struct {
	Accepted int               `json:"accepted"`
	Rejected int               `json:"rejected"`
	Errors   []BulkImportError `json:"errors"`
}

// BulkImportError — отказ одного элемента пакета.
type BulkImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// ToProto проверяет дату и собирает gRPC-запрос.
// Дата принимается в формате YYYY-MM-DD.
func (r CreateTransactionRequest) ToProto() (*ledgerv1.CreateTransactionRequest, error) {
	if r.Date == "" {
		return nil, errors.New("transaction date is required")
	}
	if _, err := time.Parse("2006-01-02", r.Date); err != nil {
		return nil, errors.New("transaction date must be YYYY-MM-DD")
	}
	return &ledgerv1.CreateTransactionRequest{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}, nil
}

// TransactionToResponse переводит расход из gRPC в HTTP-ответ.
func TransactionToResponse(tx *ledgerv1.Transaction) TransactionResponse {
	if tx == nil {
		return TransactionResponse{}
	}
	return TransactionResponse{
		ID:          int(tx.GetId()),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate(),
	}
}

// ToProto собирает gRPC-запрос бюджета.
func (r CreateBudgetRequest) ToProto() *ledgerv1.CreateBudgetRequest {
	return &ledgerv1.CreateBudgetRequest{
		Category: r.Category,
		Limit:    r.Limit,
	}
}

// BudgetToResponse переводит бюджет из gRPC в HTTP-ответ.
func BudgetToResponse(b *ledgerv1.Budget) BudgetResponse {
	if b == nil {
		return BudgetResponse{}
	}
	return BudgetResponse{
		Category: b.GetCategory(),
		Limit:    b.GetLimit(),
		Period:   b.GetPeriod(),
	}
}
