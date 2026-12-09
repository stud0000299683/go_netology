// Пакет app собирает Auth: база, миграции, репозиторий и выпуск токенов.
package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"auth/internal/db"
	"auth/internal/migrate"
	"auth/internal/repository/pg"
	"auth/internal/service"
	"auth/internal/token"
)

// New открывает базу, накатывает миграции и возвращает готовый сервис.
// close закрывает пул. При ошибке close равен nil.
func New(ctx context.Context) (*service.Auth, func(), error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, nil, errorsEmptySecret()
	}
	ttl, err := tokenTTL()
	if err != nil {
		return nil, nil, err
	}

	database, err := db.Open(ctx, db.DSN())
	if err != nil {
		return nil, nil, fmt.Errorf("подключение к PostgreSQL: %w", err)
	}
	if err := migrate.Up(ctx, database); err != nil {
		_ = database.Close()
		return nil, nil, fmt.Errorf("миграции: %w", err)
	}
	log.Println("миграции Auth применены")

	svc, err := service.New(pg.NewUserRepository(database), token.New([]byte(secret), ttl))
	if err != nil {
		_ = database.Close()
		return nil, nil, fmt.Errorf("сервис Auth: %w", err)
	}
	log.Println("подключение к PostgreSQL установлено")
	return svc, func() { _ = database.Close() }, nil
}

func tokenTTL() (time.Duration, error) {
	raw := os.Getenv("JWT_TTL")
	if raw == "" {
		return 24 * time.Hour, nil
	}
	ttl, err := time.ParseDuration(raw)
	if err != nil || ttl <= 0 {
		return 0, fmt.Errorf("JWT_TTL=%q: нужна положительная длительность, например 24h", raw)
	}
	return ttl, nil
}

func errorsEmptySecret() error {
	return fmt.Errorf("JWT_SECRET пуст")
}
