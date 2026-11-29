package grpcserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ledger/internal/domain"
	ledgerv1 "ledger/ledger/v1"
)

func TestAddTransactionStatusMapping(t *testing.T) {
	svc := newFakeService()
	server := New(svc)
	ctx := context.Background()

	_, err := server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 0, Category: "еда", Description: "пусто", Date: "2025-09-10",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument, err = %v", status.Code(err), err)
	}

	_, err = server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 10, Category: "еда", Date: "вчера",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument", status.Code(err))
	}

	if _, err := server.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: "еда", Limit: 100}); err != nil {
		t.Fatalf("бюджет: %v", err)
	}
	if _, err := server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 40, Category: "еда", Description: "ланч", Date: "2025-09-10",
	}); err != nil {
		t.Fatalf("первая трата: %v", err)
	}
	_, err = server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 70, Category: "еда", Description: "ужин", Date: "2025-09-11",
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %s, want FailedPrecondition", status.Code(err))
	}

	svc.fail = errors.New("db down")
	_, err = server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 1, Category: "транспорт", Description: "автобус", Date: "2025-09-12",
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %s, want Internal", status.Code(err))
	}

	svc.fail = context.DeadlineExceeded
	_, err = server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 1, Category: "транспорт", Description: "автобус", Date: "2025-09-12",
	})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("code = %s, want DeadlineExceeded", status.Code(err))
	}
}

func TestReportAndLists(t *testing.T) {
	svc := newFakeService()
	server := New(svc)
	ctx := context.Background()

	_, err := server.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{From: "2025-09-30", To: "2025-09-01"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument", status.Code(err))
	}

	if _, err := server.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: "", Limit: 10}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("пустая категория: code = %s", status.Code(err))
	}
	budget, err := server.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: "еда", Limit: 5000})
	if err != nil || budget.GetCategory() != "еда" || budget.GetLimit() != 5000 {
		t.Fatalf("budget = %+v, err = %v", budget, err)
	}
	if _, err := server.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		Amount: 450, Category: "еда", Description: "ланч", Date: "2025-09-10",
	}); err != nil {
		t.Fatalf("трата: %v", err)
	}

	listed, err := server.ListTransactions(ctx, nil)
	if err != nil || len(listed.GetTransactions()) != 1 || listed.GetTransactions()[0].GetDate() != "2025-09-10" {
		t.Fatalf("transactions = %+v, err = %v", listed, err)
	}
	budgets, err := server.ListBudgets(ctx, nil)
	if err != nil || len(budgets.GetBudgets()) != 1 {
		t.Fatalf("budgets = %+v, err = %v", budgets, err)
	}
	report, err := server.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{From: "2025-09-01", To: "2025-09-30"})
	if err != nil || report.GetTotals()["еда"] != 450 {
		t.Fatalf("report = %+v, err = %v", report.GetTotals(), err)
	}
}

type fakeService struct {
	budgets map[string]domain.Budget
	txs     []domain.Transaction
	nextID  int
	fail    error
}

func newFakeService() *fakeService {
	return &fakeService{budgets: map[string]domain.Budget{}}
}

func (f *fakeService) SetBudget(_ context.Context, budget domain.Budget) error {
	if f.fail != nil {
		return f.fail
	}
	if err := budget.Validate(); err != nil {
		return err
	}
	f.budgets[budget.Category] = budget
	return nil
}

func (f *fakeService) ListBudgets(context.Context) ([]domain.Budget, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	result := make([]domain.Budget, 0, len(f.budgets))
	for _, item := range f.budgets {
		result = append(result, item)
	}
	return result, nil
}

func (f *fakeService) AddTransaction(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if f.fail != nil {
		return domain.Transaction{}, f.fail
	}
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	if budget, ok := f.budgets[tx.Category]; ok {
		var spent float64
		for _, item := range f.txs {
			if item.Category == tx.Category {
				spent += item.Amount
			}
		}
		if spent+tx.Amount > budget.Limit {
			return domain.Transaction{}, domain.ErrBudgetExceeded
		}
	}
	f.nextID++
	tx.ID = f.nextID
	f.txs = append(f.txs, tx)
	return tx, nil
}

func (f *fakeService) ListTransactions(context.Context) ([]domain.Transaction, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	result := make([]domain.Transaction, len(f.txs))
	copy(result, f.txs)
	return result, nil
}

func (f *fakeService) GetReportSummary(_ context.Context, from, to time.Time) (map[string]float64, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	totals := map[string]float64{}
	for _, tx := range f.txs {
		if tx.Date.Before(from) || tx.Date.After(to) {
			continue
		}
		totals[tx.Category] += tx.Amount
	}
	return totals, nil
}

func (f *fakeService) ImportTransactions(context.Context, []domain.IndexedTransaction, int) (domain.ImportSummary, error) {
	return domain.ImportSummary{Errors: []domain.ImportError{}}, nil
}
