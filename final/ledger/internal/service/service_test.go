package service

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"ledger/internal/domain"
)

func TestBudgetIsMonthlyAndPerUser(t *testing.T) {
	svc := New(newMemBudgets(), newMemTx(), nil)
	ctx := context.Background()
	sept := time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)
	oct := time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)

	if _, err := svc.SetBudget(ctx, 1, domain.Budget{Category: "еда", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTransaction(ctx, 1, domain.Transaction{Amount: 60, Category: "еда", Date: sept}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AddTransaction(ctx, 1, domain.Transaction{Amount: 50, Category: "еда", Date: sept.AddDate(0, 0, 1)})
	if !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Fatalf("ожидалось превышение, получено %v", err)
	}
	if _, err := svc.AddTransaction(ctx, 1, domain.Transaction{Amount: 80, Category: "еда", Date: oct}); err != nil {
		t.Fatalf("новый месяц должен начаться заново: %v", err)
	}
	if _, err := svc.AddTransaction(ctx, 2, domain.Transaction{Amount: 500, Category: "еда", Date: sept}); err != nil {
		t.Fatalf("чужой бюджет не должен ограничивать другого пользователя: %v", err)
	}

	items, err := svc.ListTransactions(ctx, 2, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].UserID != 2 {
		t.Fatalf("список пользователя 2 = %+v", items)
	}

	report, err := svc.GetReport(ctx, 1, sept, oct)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 140 {
		t.Fatalf("итог = %v", report.Total)
	}
	if len(report.Categories) != 1 || report.Categories[0].Percent != 140 {
		t.Fatalf("категории = %+v", report.Categories)
	}
}

func TestCentsBoundaryAndImport(t *testing.T) {
	svc := New(newMemBudgets(), newMemTx(), nil)
	ctx := context.Background()
	day := time.Date(2025, 9, 10, 15, 0, 0, 0, time.UTC)
	if _, err := svc.SetBudget(ctx, 1, domain.Budget{Category: "еда", Limit: 10.20}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTransaction(ctx, 1, domain.Transaction{Amount: 10.10, Category: "еда", Date: day}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AddTransaction(ctx, 1, domain.Transaction{Amount: 0.11, Category: "еда", Date: day})
	if !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Fatalf("копейка сверх лимита: %v", err)
	}

	fresh := New(newMemBudgets(), newMemTx(), nil)
	if _, err := fresh.SetBudget(ctx, 1, domain.Budget{Category: "еда", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	csv := []byte("amount,category,description,date\n40,еда,a,2025-09-10\n0,еда,b,2025-09-10\n70,еда,c,2025-09-10\n80,еда,d,2025-10-01\n")
	summary, err := fresh.ImportCSV(ctx, 1, csv)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Accepted != 2 || summary.Rejected != 2 {
		t.Fatalf("сводка = %+v", summary)
	}
}

type memBudgets struct {
	mu    sync.Mutex
	items map[string]domain.Budget
}

func newMemBudgets() *memBudgets {
	return &memBudgets{items: map[string]domain.Budget{}}
}

func (m *memBudgets) Save(_ context.Context, budget domain.Budget) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[budgetKey(budget.UserID, budget.Category)] = budget
	return nil
}

func (m *memBudgets) Find(_ context.Context, userID int64, category string) (domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[budgetKey(userID, category)]
	if !ok {
		return domain.Budget{}, domain.ErrNotFound
	}
	return item, nil
}

func (m *memBudgets) List(_ context.Context, userID int64) ([]domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []domain.Budget
	for _, item := range m.items {
		if item.UserID == userID {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Category < result[j].Category })
	return result, nil
}

func budgetKey(userID int64, category string) string {
	return strconv.FormatInt(userID, 10) + ":" + category
}

type memTx struct {
	mu    sync.Mutex
	items []domain.Transaction
	next  int64
}

func newMemTx() *memTx {
	return &memTx{}
}

func (m *memTx) Add(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	tx.ID = m.next
	m.items = append(m.items, tx)
	return tx, nil
}

func (m *memTx) List(_ context.Context, userID int64, from, to *time.Time) ([]domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []domain.Transaction
	for i := len(m.items) - 1; i >= 0; i-- {
		item := m.items[i]
		if item.UserID != userID {
			continue
		}
		if from != nil && item.Date.Before(*from) {
			continue
		}
		if to != nil && item.Date.After(*to) {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func (m *memTx) SumMonth(_ context.Context, userID int64, category string, day time.Time) (float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	next := start.AddDate(0, 1, 0)
	var spent float64
	for _, item := range m.items {
		if item.UserID == userID && item.Category == category && !item.Date.Before(start) && item.Date.Before(next) {
			spent += item.Amount
		}
	}
	return spent, nil
}

func (m *memTx) SumByPeriod(_ context.Context, userID int64, from, to time.Time) ([]domain.CategoryTotal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	totals := map[string]float64{}
	for _, item := range m.items {
		if item.UserID != userID || item.Date.Before(from) || item.Date.After(to) {
			continue
		}
		totals[item.Category] += item.Amount
	}
	var result []domain.CategoryTotal
	for category, total := range totals {
		result = append(result, domain.CategoryTotal{Category: category, Total: total})
	}
	return result, nil
}
