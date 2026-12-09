package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"auth/internal/domain"
	"auth/internal/token"
)

type memUsers struct {
	byEmail map[string]domain.User
	next    int64
}

func (m *memUsers) Create(_ context.Context, email, passwordHash string) (int64, error) {
	if _, ok := m.byEmail[email]; ok {
		return 0, domain.ErrEmailTaken
	}
	m.next++
	m.byEmail[email] = domain.User{ID: m.next, Email: email, PasswordHash: passwordHash}
	return m.next, nil
}

func (m *memUsers) FindByEmail(_ context.Context, email string) (domain.User, error) {
	user, ok := m.byEmail[email]
	if !ok {
		return domain.User{}, domain.ErrBadCredentials
	}
	return user, nil
}

func newAuth(t *testing.T) *Auth {
	t.Helper()
	svc, err := New(&memUsers{byEmail: map[string]domain.User{}}, token.New([]byte("test-secret"), time.Hour))
	if err != nil {
		t.Fatalf("сервис: %v", err)
	}
	return svc
}

func TestRegisterAndLogin(t *testing.T) {
	svc := newAuth(t)
	ctx := context.Background()

	raw, err := svc.Register(ctx, " Demo@Example.com ", "secret1")
	if err != nil {
		t.Fatalf("регистрация: %v", err)
	}
	id, err := token.Parse(raw, []byte("test-secret"))
	if err != nil || id != 1 {
		t.Fatalf("токен id=%d err=%v", id, err)
	}

	if _, err := svc.Register(ctx, "demo@example.com", "secret1"); !errors.Is(err, domain.ErrEmailTaken) {
		t.Fatalf("повтор email: %v", err)
	}
	if _, err := svc.Register(ctx, "bad", "secret1"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("короткий email: %v", err)
	}
	if _, err := svc.Register(ctx, "a@b.co", "123"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("короткий пароль: %v", err)
	}

	logged, err := svc.Login(ctx, "demo@example.com", "secret1")
	if err != nil {
		t.Fatalf("вход: %v", err)
	}
	if _, err := token.Parse(logged, []byte("test-secret")); err != nil {
		t.Fatalf("токен входа: %v", err)
	}
	if _, err := svc.Login(ctx, "demo@example.com", "wrong"); !errors.Is(err, domain.ErrBadCredentials) {
		t.Fatalf("неверный пароль: %v", err)
	}
	if _, err := svc.Login(ctx, "nobody@example.com", "secret1"); !errors.Is(err, domain.ErrBadCredentials) {
		t.Fatalf("неизвестный email: %v", err)
	}
}
