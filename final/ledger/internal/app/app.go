// Пакет app собирает Ledger и не отдаёт наружу детали PostgreSQL и Redis.
package app

import (
	"context"
	"fmt"
	"log"

	"ledger/internal/cache"
	"ledger/internal/db"
	"ledger/internal/migrate"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

// New открывает базу и Redis, накатывает миграции и возвращает сервис.
// При ошибке close равен nil.
func New(ctx context.Context) (service.Service, func(), error) {
	database, err := db.Open(ctx, db.DSN())
	if err != nil {
		return nil, nil, fmt.Errorf("подключение к PostgreSQL: %w", err)
	}
	if err := migrate.Up(ctx, database); err != nil {
		_ = database.Close()
		return nil, nil, fmt.Errorf("миграции: %w", err)
	}
	log.Println("миграции Ledger применены")

	cacheStore, err := cache.Open(ctx)
	if err != nil {
		_ = database.Close()
		return nil, nil, fmt.Errorf("подключение к Redis: %w", err)
	}

	svc := service.New(
		pg.NewBudgetRepository(database),
		pg.NewTransactionRepository(database),
		cacheStore,
	)
	log.Println("подключение к PostgreSQL установлено")
	log.Println("подключение к Redis установлено")
	return svc, func() {
		_ = cacheStore.Close()
		_ = database.Close()
	}, nil
}
