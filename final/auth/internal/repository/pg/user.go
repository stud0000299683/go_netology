// Пакет pg хранит пользователей в PostgreSQL.
package pg

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"auth/internal/domain"
)

// UserRepository работает с таблицей users.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository связывает репозиторий с пулом соединений.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create сохраняет email и хеш пароля. Повтор email возвращает ErrEmailTaken.
func (r *UserRepository) Create(ctx context.Context, email, passwordHash string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash)
		VALUES ($1, $2)
		RETURNING id
	`, email, passwordHash).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return 0, domain.ErrEmailTaken
		}
		return 0, err
	}
	return id, nil
}

// FindByEmail ищет учётную запись. Если строки нет, возвращает ErrBadCredentials:
// вызывающему не нужно отдельно решать, существует ли email.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	var user domain.User
	err := r.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrBadCredentials
	}
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}
