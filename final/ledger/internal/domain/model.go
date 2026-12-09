// Пакет domain хранит сущности учёта и контракты хранилища.
// Он не знает ни про PostgreSQL, ни про gRPC.
package domain

import (
	"context"
	"errors"
	"math"
	"time"
	"unicode/utf8"
)

// ErrBudgetExceeded возвращается, когда трата не помещается в месячный лимит категории.
var ErrBudgetExceeded = errors.New("превышен бюджет")

// ErrNotFound возвращается, когда бюджет категории ещё не задан.
var ErrNotFound = errors.New("не найдено")

// ErrInvalid — ошибка входных данных. Текст можно показать клиенту.
var ErrInvalid = errors.New("неверные данные")

// ValidationError хранит понятный текст ошибки.
type ValidationError struct {
	Msg string
}

func (e ValidationError) Error() string {
	return e.Msg
}

func (e ValidationError) Unwrap() error {
	return ErrInvalid
}

// Invalid собирает ошибку проверки с текстом для клиента.
func Invalid(msg string) error {
	return ValidationError{Msg: msg}
}

func positiveAmount(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0
}

// Transaction — расход одного пользователя.
type Transaction struct {
	ID          int64
	UserID      int64
	Amount      float64
	Category    string
	Description string
	Date        time.Time
}

// Validate проверяет поля, которые пришли от клиента.
// UserID выставляет сервис, поэтому здесь он не смотрится.
func (tx Transaction) Validate() error {
	if !positiveAmount(tx.Amount) {
		return Invalid("сумма должна быть больше нуля")
	}
	if tx.Category == "" {
		return Invalid("категория не должна быть пустой")
	}
	if utf8.RuneCountInString(tx.Category) > 100 {
		return Invalid("категория слишком длинная")
	}
	if utf8.RuneCountInString(tx.Description) > 500 {
		return Invalid("описание слишком длинное")
	}
	if tx.Date.IsZero() {
		return Invalid("нужна дата")
	}
	return nil
}

// Budget — месячный лимит трат на одну категорию.
// Один и тот же лимит действует в каждом календарном месяце.
type Budget struct {
	UserID   int64
	Category string
	Limit    float64
}

// Validate проверяет, что бюджет можно сохранить.
func (b Budget) Validate() error {
	if !positiveAmount(b.Limit) {
		return Invalid("лимит должен быть больше нуля")
	}
	if b.Category == "" {
		return Invalid("категория не должна быть пустой")
	}
	if utf8.RuneCountInString(b.Category) > 100 {
		return Invalid("категория слишком длинная")
	}
	return nil
}

// ImportError — отказ одной строки CSV. Line — номер строки в файле, первая строка имеет номер 1.
type ImportError struct {
	Line  int
	Error string
}

// ImportSummary — итог загрузки CSV. Часть строк может сохраниться, часть — нет.
type ImportSummary struct {
	Accepted int
	Rejected int
	Errors   []ImportError
}

// CategoryTotal — сумма трат одной категории за период.
type CategoryTotal struct {
	Category string
	Total    float64
}

// CategoryStat — строка отчёта: траты, лимит и процент от лимита.
type CategoryStat struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Limit    float64 `json:"limit"`
	Percent  float64 `json:"percent"`
}

// Report — сводка за выбранные даты.
type Report struct {
	From       time.Time
	To         time.Time
	Total      float64
	Categories []CategoryStat
}

// BudgetRepository описывает операции с бюджетами одного пользователя.
type BudgetRepository interface {
	Save(ctx context.Context, budget Budget) error
	Find(ctx context.Context, userID int64, category string) (Budget, error)
	List(ctx context.Context, userID int64) ([]Budget, error)
}

// TransactionRepository описывает операции с тратами одного пользователя.
type TransactionRepository interface {
	Add(ctx context.Context, tx Transaction) (Transaction, error)
	List(ctx context.Context, userID int64, from, to *time.Time) ([]Transaction, error)
	SumMonth(ctx context.Context, userID int64, category string, day time.Time) (float64, error)
	SumByPeriod(ctx context.Context, userID int64, from, to time.Time) ([]CategoryTotal, error)
}
