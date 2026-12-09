// Пакет domain описывает пользователя и ошибки входа.
// Здесь нет ни PostgreSQL, ни gRPC.
package domain

import "errors"

// ErrEmailTaken возвращается, когда email уже есть в базе.
var ErrEmailTaken = errors.New("пользователь уже зарегистрирован")

// ErrBadCredentials возвращается и при неверном пароле, и при неизвестном email.
var ErrBadCredentials = errors.New("неверный email или пароль")

// ErrInvalid — ошибка проверки входных данных. Текст можно отдать клиенту.
var ErrInvalid = errors.New("неверные данные")

// ValidationError хранит текст, который увидит пользователь.
type ValidationError struct {
	Msg string
}

func (e ValidationError) Error() string {
	return e.Msg
}

func (e ValidationError) Unwrap() error {
	return ErrInvalid
}

// User — учётная запись. PasswordHash — это bcrypt, не исходный пароль.
type User struct {
	ID           int64
	Email        string
	PasswordHash string
}
