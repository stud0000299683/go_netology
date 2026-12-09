// Пакет grpcserver принимает вызовы LedgerService и передаёт их в сервис учёта.
package grpcserver

import (
	"context"
	"errors"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ledger/internal/domain"
	"ledger/internal/service"
	"ledger/internal/userid"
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

// AddTransaction сохраняет расход и проверяет месячный лимит.
func (s *Server) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	tx, err := transactionFromCreate(req)
	if err != nil {
		return nil, toStatus(err)
	}
	stored, err := s.svc.AddTransaction(ctx, userID, tx)
	if err != nil {
		return nil, toStatus(err)
	}
	return transactionToProto(stored), nil
}

// ListTransactions возвращает траты пользователя.
func (s *Server) ListTransactions(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &ledgerv1.ListTransactionsRequest{}
	}
	from, to, err := optionalDates(req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, toStatus(err)
	}
	items, err := s.svc.ListTransactions(ctx, userID, from, to)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &ledgerv1.ListTransactionsResponse{Transactions: make([]*ledgerv1.Transaction, 0, len(items))}
	for _, item := range items {
		resp.Transactions = append(resp.Transactions, transactionToProto(item))
	}
	return resp, nil
}

// SetBudget создаёт или обновляет лимит категории.
func (s *Server) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	stored, err := s.svc.SetBudget(ctx, userID, domain.Budget{
		Category: req.GetCategory(),
		Limit:    req.GetLimit(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return budgetToProto(stored), nil
}

// ListBudgets возвращает бюджеты пользователя.
func (s *Server) ListBudgets(ctx context.Context, _ *ledgerv1.ListBudgetsRequest) (*ledgerv1.ListBudgetsResponse, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.svc.ListBudgets(ctx, userID)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &ledgerv1.ListBudgetsResponse{Budgets: make([]*ledgerv1.Budget, 0, len(items))}
	for _, item := range items {
		resp.Budgets = append(resp.Budgets, budgetToProto(item))
	}
	return resp, nil
}

// GetReport строит сводку за период.
func (s *Server) GetReport(ctx context.Context, req *ledgerv1.ReportRequest) (*ledgerv1.Report, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	from, err := parseDate(req.GetFrom())
	if err != nil {
		return nil, toStatus(err)
	}
	to, err := parseDate(req.GetTo())
	if err != nil {
		return nil, toStatus(err)
	}
	report, err := s.svc.GetReport(ctx, userID, from, to)
	if err != nil {
		return nil, toStatus(err)
	}
	return reportToProto(report), nil
}

// ImportCSV проводит строки файла. Ошибки отдельных строк приходят в сводке, а не кодом gRPC.
func (s *Server) ImportCSV(ctx context.Context, req *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportSummary, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	summary, err := s.svc.ImportCSV(ctx, userID, req.GetContent())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &ledgerv1.ImportSummary{
		Accepted: int32(summary.Accepted),
		Rejected: int32(summary.Rejected),
		Errors:   make([]*ledgerv1.ImportError, 0, len(summary.Errors)),
	}
	for _, item := range summary.Errors {
		resp.Errors = append(resp.Errors, &ledgerv1.ImportError{
			Line:  int32(item.Line),
			Error: item.Error,
		})
	}
	return resp, nil
}

// ExportCSV возвращает байты CSV.
func (s *Server) ExportCSV(ctx context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error) {
	userID, err := userFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &ledgerv1.ExportCSVRequest{}
	}
	from, to, err := optionalDates(req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, toStatus(err)
	}
	content, err := s.svc.ExportCSV(ctx, userID, from, to)
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.ExportCSVResponse{Content: content}, nil
}

func userFrom(ctx context.Context) (int64, error) {
	id, ok := userid.From(ctx)
	if !ok {
		return 0, status.Error(codes.Unauthenticated, "нет пользователя")
	}
	return id, nil
}

func transactionFromCreate(req *ledgerv1.CreateTransactionRequest) (domain.Transaction, error) {
	day, err := parseDate(req.GetDate())
	if err != nil {
		return domain.Transaction{}, err
	}
	return domain.Transaction{
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        day,
	}, nil
}

func transactionToProto(tx domain.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          tx.ID,
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date.Format(dateLayout),
	}
}

func budgetToProto(budget domain.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{Category: budget.Category, Limit: budget.Limit}
}

func reportToProto(report domain.Report) *ledgerv1.Report {
	resp := &ledgerv1.Report{
		From:       report.From.Format(dateLayout),
		To:         report.To.Format(dateLayout),
		Total:      report.Total,
		Categories: make([]*ledgerv1.CategoryReport, 0, len(report.Categories)),
	}
	for _, item := range report.Categories {
		resp.Categories = append(resp.Categories, &ledgerv1.CategoryReport{
			Category: item.Category,
			Spent:    item.Spent,
			Limit:    item.Limit,
			Percent:  item.Percent,
		})
	}
	return resp
}

func parseDate(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, domain.Invalid("нужна дата в формате YYYY-MM-DD")
	}
	day, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, domain.Invalid("дата должна быть в формате YYYY-MM-DD")
	}
	return day, nil
}

func optionalDates(fromRaw, toRaw string) (*time.Time, *time.Time, error) {
	if fromRaw == "" && toRaw == "" {
		return nil, nil, nil
	}
	from, err := parseDate(fromRaw)
	if err != nil {
		return nil, nil, err
	}
	to, err := parseDate(toRaw)
	if err != nil {
		return nil, nil, err
	}
	return &from, &to, nil
}

func toStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "превышено время запроса")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "запрос отменён")
	default:
		log.Printf("внутренняя ошибка ledger: %v", err)
		return status.Error(codes.Internal, "внутренняя ошибка")
	}
}
