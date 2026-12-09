package pg

import (
	"context"
	"database/sql"
	"errors"

	"ledger/internal/domain"
)

// BudgetRepository хранит месячные лимиты в таблице budgets.
type BudgetRepository struct {
	db *sql.DB
}

// NewBudgetRepository связывает репозиторий с пулом соединений.
func NewBudgetRepository(db *sql.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

// Save создаёт бюджет или обновляет лимит той же категории пользователя.
func (r *BudgetRepository) Save(ctx context.Context, budget domain.Budget) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO budgets (user_id, category, limit_amount)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount
	`, budget.UserID, budget.Category, budget.Limit)
	return err
}

// Find возвращает бюджет категории. Если его нет, это ErrNotFound, а не ошибка базы.
func (r *BudgetRepository) Find(ctx context.Context, userID int64, category string) (domain.Budget, error) {
	var budget domain.Budget
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, category, limit_amount::float8
		FROM budgets
		WHERE user_id = $1 AND category = $2
	`, userID, category).Scan(&budget.UserID, &budget.Category, &budget.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Budget{}, err
	}
	return budget, nil
}

// List возвращает бюджеты пользователя по алфавиту категорий.
func (r *BudgetRepository) List(ctx context.Context, userID int64) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, category, limit_amount::float8
		FROM budgets
		WHERE user_id = $1
		ORDER BY category
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]domain.Budget, 0)
	for rows.Next() {
		var item domain.Budget
		if err := rows.Scan(&item.UserID, &item.Category, &item.Limit); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
