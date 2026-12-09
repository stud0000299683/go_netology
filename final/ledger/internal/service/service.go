// Пакет service применяет правила учёта и ходит в хранилище только через интерфейсы домена.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"ledger/internal/csvio"
	"ledger/internal/domain"
)

const (
	budgetsCacheTTL = 30 * time.Second
	reportCacheTTL  = 30 * time.Second
)

// Service — операции учёта для одного пользователя.
type Service interface {
	SetBudget(ctx context.Context, userID int64, budget domain.Budget) (domain.Budget, error)
	ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error)
	AddTransaction(ctx context.Context, userID int64, tx domain.Transaction) (domain.Transaction, error)
	ListTransactions(ctx context.Context, userID int64, from, to *time.Time) ([]domain.Transaction, error)
	GetReport(ctx context.Context, userID int64, from, to time.Time) (domain.Report, error)
	ImportCSV(ctx context.Context, userID int64, content []byte) (domain.ImportSummary, error)
	ExportCSV(ctx context.Context, userID int64, from, to *time.Time) ([]byte, error)
}

// Cache хранит короткие JSON-ответы. Конкретный Redis сервис не импортирует.
type Cache interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	DelByPrefix(ctx context.Context, prefix string) error
}

// Ledger связывает правило бюджета с репозиториями.
type Ledger struct {
	budgets domain.BudgetRepository
	txs     domain.TransactionRepository
	cache   Cache
	locks   sync.Map
}

// New собирает сервис. cache может быть nil: тогда ответы каждый раз читаются из базы.
func New(budgets domain.BudgetRepository, txs domain.TransactionRepository, cache Cache) Service {
	return &Ledger{budgets: budgets, txs: txs, cache: cache}
}

// SetBudget сохраняет месячный лимит категории и сбрасывает кеш отчётов: процент зависит от лимита.
func (s *Ledger) SetBudget(ctx context.Context, userID int64, budget domain.Budget) (domain.Budget, error) {
	if err := requireUser(userID); err != nil {
		return domain.Budget{}, err
	}
	budget.UserID = userID
	budget.Category = strings.TrimSpace(budget.Category)
	budget.Limit = money(budget.Limit)
	if err := budget.Validate(); err != nil {
		return domain.Budget{}, err
	}
	if err := s.budgets.Save(ctx, budget); err != nil {
		return domain.Budget{}, err
	}
	s.invalidateBudgets(ctx, userID)
	s.invalidateReports(ctx, userID)
	return budget, nil
}

// ListBudgets возвращает бюджеты пользователя. Повтор в течение TTL читается из кеша.
func (s *Ledger) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	if err := requireUser(userID); err != nil {
		return nil, err
	}
	key := budgetsKey(userID)
	if raw, ok := s.readCache(ctx, key); ok {
		var cached []domain.Budget
		if err := json.Unmarshal([]byte(raw), &cached); err == nil {
			if cached == nil {
				cached = []domain.Budget{}
			}
			return cached, nil
		}
		log.Printf("кеш бюджетов повреждён, читаю базу")
	}
	items, err := s.budgets.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.Budget{}
	}
	s.writeCache(ctx, key, items, budgetsCacheTTL)
	return items, nil
}

// AddTransaction проверяет поля и месячный лимит категории, затем сохраняет расход.
// Категория без бюджета принимается без ограничения суммы.
// Лимит один на категорию и действует заново в каждом календарном месяце.
// Замок на пару пользователь+категория не даёт двум параллельным запросам вместе пройти лимит.
func (s *Ledger) AddTransaction(ctx context.Context, userID int64, tx domain.Transaction) (domain.Transaction, error) {
	if err := requireUser(userID); err != nil {
		return domain.Transaction{}, err
	}
	tx.UserID = userID
	tx.Category = strings.TrimSpace(tx.Category)
	tx.Description = strings.TrimSpace(tx.Description)
	tx.Date = dateOnly(tx.Date)
	tx.Amount = money(tx.Amount)
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, err
	}

	unlock := s.lock(userID, tx.Category)
	defer unlock()

	budget, err := s.budgets.Find(ctx, userID, tx.Category)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.Transaction{}, err
	}
	if err == nil {
		spent, err := s.txs.SumMonth(ctx, userID, tx.Category, tx.Date)
		if err != nil {
			return domain.Transaction{}, err
		}
		// Сравнение в копейках, чтобы 0.1 + 0.2 не проскочили мимо лимита из-за float.
		if cents(spent)+cents(tx.Amount) > cents(budget.Limit) {
			return domain.Transaction{}, domain.ErrBudgetExceeded
		}
	}

	stored, err := s.txs.Add(ctx, tx)
	if err != nil {
		return domain.Transaction{}, err
	}
	s.invalidateReports(ctx, userID)
	return stored, nil
}

// ListTransactions возвращает траты пользователя. Обе даты пустые — значит, без фильтра.
func (s *Ledger) ListTransactions(ctx context.Context, userID int64, from, to *time.Time) ([]domain.Transaction, error) {
	if err := requireUser(userID); err != nil {
		return nil, err
	}
	if err := optionalRange(from, to); err != nil {
		return nil, err
	}
	items, err := s.txs.List(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.Transaction{}
	}
	return items, nil
}

// GetReport считает траты по категориям, процент месячного лимита и общий итог.
// В отчёт попадают и категории с бюджетом, даже если за период трат не было.
func (s *Ledger) GetReport(ctx context.Context, userID int64, from, to time.Time) (domain.Report, error) {
	if err := requireUser(userID); err != nil {
		return domain.Report{}, err
	}
	from = dateOnly(from)
	to = dateOnly(to)
	if from.IsZero() || to.IsZero() {
		return domain.Report{}, domain.Invalid("нужны даты from и to")
	}
	if to.Before(from) {
		return domain.Report{}, domain.Invalid("дата to раньше from")
	}

	key := reportKey(userID, from, to)
	if raw, ok := s.readCache(ctx, key); ok {
		var cached domain.Report
		if err := json.Unmarshal([]byte(raw), &cached); err == nil {
			if cached.Categories == nil {
				cached.Categories = []domain.CategoryStat{}
			}
			return cached, nil
		}
		log.Printf("кеш отчёта повреждён, считаю по базе")
	}

	sums, err := s.txs.SumByPeriod(ctx, userID, from, to)
	if err != nil {
		return domain.Report{}, err
	}
	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return domain.Report{}, err
	}
	report := buildReport(from, to, sums, budgets)
	s.writeCache(ctx, key, report, reportCacheTTL)
	return report, nil
}

// ImportCSV проводит строки файла по порядку.
// Порядок важен: лимит считается по уже сохранённым тратам, а не по параллельным строкам.
func (s *Ledger) ImportCSV(ctx context.Context, userID int64, content []byte) (domain.ImportSummary, error) {
	if err := requireUser(userID); err != nil {
		return domain.ImportSummary{}, err
	}
	parsed, err := csvio.Parse(content)
	if err != nil {
		return domain.ImportSummary{}, err
	}
	summary := domain.ImportSummary{Errors: append([]domain.ImportError{}, parsed.Errors...)}
	summary.Rejected = len(parsed.Errors)
	for _, row := range parsed.Rows {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if _, err := s.AddTransaction(ctx, userID, row.Tx); err != nil {
			summary.Rejected++
			summary.Errors = append(summary.Errors, domain.ImportError{Line: row.Line, Error: err.Error()})
			continue
		}
		summary.Accepted++
	}
	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Line < summary.Errors[j].Line
	})
	if summary.Errors == nil {
		summary.Errors = []domain.ImportError{}
	}
	return summary, nil
}

// ExportCSV выгружает траты пользователя. Пустые даты означают все записи.
func (s *Ledger) ExportCSV(ctx context.Context, userID int64, from, to *time.Time) ([]byte, error) {
	items, err := s.ListTransactions(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	return csvio.Format(items), nil
}

func buildReport(from, to time.Time, sums []domain.CategoryTotal, budgets []domain.Budget) domain.Report {
	spent := map[string]float64{}
	limits := map[string]float64{}
	names := map[string]struct{}{}
	for _, row := range sums {
		spent[row.Category] = row.Total
		names[row.Category] = struct{}{}
	}
	for _, budget := range budgets {
		limits[budget.Category] = budget.Limit
		names[budget.Category] = struct{}{}
	}
	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	report := domain.Report{
		From:       from,
		To:         to,
		Categories: make([]domain.CategoryStat, 0, len(ordered)),
	}
	for _, name := range ordered {
		item := domain.CategoryStat{
			Category: name,
			Spent:    money(spent[name]),
			Limit:    money(limits[name]),
		}
		item.Percent = percent(item.Spent, item.Limit)
		report.Total = money(report.Total + item.Spent)
		report.Categories = append(report.Categories, item)
	}
	return report
}

func (s *Ledger) lock(userID int64, category string) func() {
	key := fmt.Sprintf("%d\x00%s", userID, category)
	value, _ := s.locks.LoadOrStore(key, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func requireUser(userID int64) error {
	if userID <= 0 {
		return errors.New("пустой пользователь")
	}
	return nil
}

func optionalRange(from, to *time.Time) error {
	if from == nil && to == nil {
		return nil
	}
	if from == nil || to == nil {
		return domain.Invalid("нужны обе даты from и to")
	}
	if to.Before(*from) {
		return domain.Invalid("дата to раньше from")
	}
	return nil
}

func dateOnly(day time.Time) time.Time {
	if day.IsZero() {
		return time.Time{}
	}
	year, month, date := day.Date()
	return time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
}

func money(value float64) float64 {
	return math.Round(value*100) / 100
}

func cents(value float64) int64 {
	return int64(math.Round(value * 100))
}

func percent(spent, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	return math.Round(spent/limit*10000) / 100
}

// Ключ содержит id пользователя, чтобы ответ одного человека не попал другому.
func budgetsKey(userID int64) string {
	return fmt.Sprintf("u:%d:budgets", userID)
}

func reportKey(userID int64, from, to time.Time) string {
	return fmt.Sprintf("u:%d:report:%s:%s", userID, from.Format("2006-01-02"), to.Format("2006-01-02"))
}

func reportPrefix(userID int64) string {
	return fmt.Sprintf("u:%d:report:", userID)
}

func (s *Ledger) readCache(ctx context.Context, key string) (string, bool) {
	if s.cache == nil {
		return "", false
	}
	raw, ok, err := s.cache.Get(ctx, key)
	if err != nil {
		log.Printf("кеш %s недоступен, читаю базу: %v", key, err)
		return "", false
	}
	return raw, ok
}

func (s *Ledger) writeCache(ctx context.Context, key string, value any, ttl time.Duration) {
	if s.cache == nil {
		return
	}
	payload, err := json.Marshal(value)
	if err != nil {
		log.Printf("не удалось сериализовать %s: %v", key, err)
		return
	}
	if err := s.cache.Set(ctx, key, string(payload), ttl); err != nil {
		log.Printf("не удалось записать кеш %s: %v", key, err)
	}
}

func (s *Ledger) invalidateBudgets(ctx context.Context, userID int64) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Del(ctx, budgetsKey(userID)); err != nil {
		log.Printf("не удалось сбросить кеш бюджетов: %v", err)
	}
}

func (s *Ledger) invalidateReports(ctx context.Context, userID int64) {
	if s.cache == nil {
		return
	}
	if err := s.cache.DelByPrefix(ctx, reportPrefix(userID)); err != nil {
		log.Printf("не удалось сбросить кеш отчётов: %v", err)
	}
}
