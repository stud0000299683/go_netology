// Пакет service регистрирует пользователя и выдаёт JWT.
package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"auth/internal/domain"
	"auth/internal/password"
)

// Users — хранилище, которое нужно сервису. Реализация живёт в repository/pg.
type Users interface {
	Create(ctx context.Context, email, passwordHash string) (int64, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

// Tokens выпускает JWT. Проверка токена стоит в Gateway.
type Tokens interface {
	Issue(userID int64, email string) (string, error)
}

// Auth связывает проверки, хеш пароля и выпуск токена.
type Auth struct {
	users     Users
	tokens    Tokens
	dummyHash string
}

// New собирает сервис. dummyHash нужен, чтобы ответ на неизвестный email
// занимал примерно столько же времени, сколько сверка bcrypt.
func New(users Users, tokens Tokens) (*Auth, error) {
	dummy, err := password.Hash("dummy-password")
	if err != nil {
		return nil, err
	}
	return &Auth{users: users, tokens: tokens, dummyHash: dummy}, nil
}

// Register создаёт пользователя и сразу возвращает токен, чтобы таблица могла работать без второго запроса.
func (a *Auth) Register(ctx context.Context, email, rawPassword string) (string, error) {
	email = normalizeEmail(email)
	if err := validateNewPassword(email, rawPassword); err != nil {
		return "", err
	}
	hash, err := password.Hash(rawPassword)
	if err != nil {
		return "", err
	}
	id, err := a.users.Create(ctx, email, hash)
	if err != nil {
		return "", err
	}
	return a.tokens.Issue(id, email)
}

// Login проверяет пароль и возвращает новый токен.
func (a *Auth) Login(ctx context.Context, email, rawPassword string) (string, error) {
	email = normalizeEmail(email)
	if email == "" || rawPassword == "" {
		return "", domain.ErrBadCredentials
	}
	user, err := a.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrBadCredentials) {
			// Сверка с фиктивным хешем выравнивает время ответа.
			_ = password.Compare(a.dummyHash, rawPassword)
		}
		return "", err
	}
	if err := password.Compare(user.PasswordHash, rawPassword); err != nil {
		return "", domain.ErrBadCredentials
	}
	return a.tokens.Issue(user.ID, user.Email)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateNewPassword(email, rawPassword string) error {
	if !strings.Contains(email, "@") || utf8.RuneCountInString(email) < 5 || strings.ContainsAny(email, " \t") {
		return domain.ValidationError{Msg: "некорректный email"}
	}
	// bcrypt учитывает только первые 72 байта, более длинный пароль обрезался бы молча.
	if len(rawPassword) > 72 {
		return domain.ValidationError{Msg: "пароль слишком длинный"}
	}
	if len(rawPassword) < 6 {
		return domain.ValidationError{Msg: "пароль должен быть не короче 6 символов"}
	}
	return nil
}
