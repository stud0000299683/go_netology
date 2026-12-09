package pg

import (
	"context"
	"database/sql"
	"time"

	"ledger/internal/domain"
)

// TransactionRepository хранит траты в таблице transactions.
type TransactionRepository struct {
	db *sql.DB
}

// NewTransactionRepository связывает репозиторий с пулом соединений.
func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// Add вставляет трату и возвращает её с id из базы.
func (r *TransactionRepository) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO transactions (user_id, amount, category, description, date)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, tx.UserID, tx.Amount, tx.Category, tx.Description, tx.Date).Scan(&tx.ID)
	if err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

// List возвращает траты пользователя. Пустые границы дат означают весь период.
func (r *TransactionRepository) List(ctx context.Context, userID int64, from, to *time.Time) ([]domain.Transaction, error) {
	query := `
		SELECT id, user_id, amount::float8, category, description, date
		FROM transactions
		WHERE user_id = $1`
	args := []any{userID}
	if from != nil {
		args = append(args, *from)
		query += " AND date >= $2"
	}
	if to != nil {
		args = append(args, *to)
		if from != nil {
			query += " AND date <= $3"
		} else {
			query += " AND date <= $2"
		}
	}
	query += " ORDER BY date DESC, id DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]domain.Transaction, 0)
	for rows.Next() {
		var item domain.Transaction
		if err := rows.Scan(&item.ID, &item.UserID, &item.Amount, &item.Category, &item.Description, &item.Date); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// SumMonth считает уже сохранённые траты категории в календарном месяце даты day.
func (r *TransactionRepository) SumMonth(ctx context.Context, userID int64, category string, day time.Time) (float64, error) {
	start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	next := start.AddDate(0, 1, 0)
	var spent float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0)::float8
		FROM transactions
		WHERE user_id = $1 AND category = $2 AND date >= $3 AND date < $4
	`, userID, category, start, next).Scan(&spent)
	return spent, err
}

// SumByPeriod группирует траты пользователя по категориям за включительный интервал.
func (r *TransactionRepository) SumByPeriod(ctx context.Context, userID int64, from, to time.Time) ([]domain.CategoryTotal, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT category, COALESCE(SUM(amount), 0)::float8
		FROM transactions
		WHERE user_id = $1 AND date >= $2 AND date <= $3
		GROUP BY category
	`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]domain.CategoryTotal, 0)
	for rows.Next() {
		var item domain.CategoryTotal
		if err := rows.Scan(&item.Category, &item.Total); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
