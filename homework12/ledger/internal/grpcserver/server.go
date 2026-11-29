// Пакет grpcserver принимает вызовы LedgerService и передаёт их в сервис учёта.
package grpcserver

import (
	"context"
	"errors"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"ledger/internal/domain"
	"ledger/internal/service"
	ledgerv1 "ledger/ledger/v1"
)

const dateLayout = "2006-01-02"

// Server удовлетворяет сгенерированному LedgerServiceServer.
type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	svc service.Service
}

// New связывает gRPC-обработчики с уже собранным сервисом.
func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

// AddTransaction проверяет запрос, применяет правило бюджета и возвращает сохранённый расход.
func (s *Server) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	tx, err := transactionFromCreate(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := tx.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	stored, err := s.svc.AddTransaction(ctx, tx)
	if err != nil {
		return nil, toStatus(err)
	}
	return transactionToProto(stored), nil
}

// ListTransactions возвращает сохранённые расходы.
func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	items, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &ledgerv1.ListTransactionsResponse{
		Transactions: make([]*ledgerv1.Transaction, 0, len(items)),
	}
	for _, item := range items {
		resp.Transactions = append(resp.Transactions, transactionToProto(item))
	}
	return resp, nil
}

// SetBudget сохраняет лимит категории и возвращает принятый бюджет.
func (s *Server) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	budget := domain.Budget{
		Category: req.GetCategory(),
		Limit:    req.GetLimit(),
		Period:   req.GetPeriod(),
	}
	if err := budget.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := s.svc.SetBudget(ctx, budget); err != nil {
		return nil, toStatus(err)
	}
	return budgetToProto(budget), nil
}

// ListBudgets возвращает сохранённые бюджеты.
func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	items, err := s.svc.ListBudgets(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &ledgerv1.ListBudgetsResponse{
		Budgets: make([]*ledgerv1.Budget, 0, len(items)),
	}
	for _, item := range items {
		resp.Budgets = append(resp.Budgets, budgetToProto(item))
	}
	return resp, nil
}

// GetReportSummary считает суммы по категориям за интервал.
func (s *Server) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	from, to, err := parseRange(req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	summary, err := s.svc.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, toStatus(err)
	}
	if summary == nil {
		summary = map[string]float64{}
	}
	return &ledgerv1.ReportSummaryResponse{Totals: summary}, nil
}

func transactionFromCreate(req *ledgerv1.CreateTransactionRequest) (domain.Transaction, error) {
	if req.GetDate() == "" {
		return domain.Transaction{}, errors.New("transaction date is required")
	}
	parsed, err := time.Parse(dateLayout, req.GetDate())
	if err != nil {
		return domain.Transaction{}, errors.New("transaction date must be YYYY-MM-DD")
	}
	return domain.Transaction{
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        parsed,
	}, nil
}

func transactionToProto(tx domain.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          int64(tx.ID),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date.Format(dateLayout),
	}
}

func budgetToProto(budget domain.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{
		Category: budget.Category,
		Limit:    budget.Limit,
		Period:   budget.Period,
	}
}

func parseRange(fromRaw, toRaw string) (time.Time, time.Time, error) {
	from, err := time.Parse(dateLayout, fromRaw)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("from must be YYYY-MM-DD")
	}
	to, err := time.Parse(dateLayout, toRaw)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("to must be YYYY-MM-DD")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, errors.New("to is before from")
	}
	return from, to, nil
}

func toStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, "budget exceeded")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	default:
		log.Printf("внутренняя ошибка ledger: %v", err)
		return status.Error(codes.Internal, "internal error")
	}
}
