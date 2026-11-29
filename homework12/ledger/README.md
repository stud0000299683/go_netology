# Ledger

Учёт разделён на слои. Наружу модуль отдаёт gRPC-сервер `LedgerService`, а не библиотеку для Gateway.

```text
internal/domain            сущности, валидация и интерфейсы репозиториев
internal/repository/pg     PostgreSQL: upsert бюджета, выборки, сумма, insert расхода
internal/service           лимит, отчёт, пакетный импорт на каналах и кеш
internal/app               чтение окружения, пул базы, Redis, сборка сервиса
internal/grpcserver        реализация LedgerServiceServer, коды gRPC
internal/db                строка подключения и sql.Open
internal/cache             клиент Redis
ledger/v1                  сгенерированный код proto
```

`ledger.New` по-прежнему собирает сервис и не применяет миграции. `cmd/ledger` вызывает его и слушает `0.0.0.0:$LEDGER_PORT`. Если `LEDGER_PORT` пустой, порт `50051`.

Невалидный запрос становится `InvalidArgument`, превышение бюджета — `FailedPrecondition`, сбой базы — `Internal`. `GetReportSummary` вызывает параллельный расчёт из сервиса.

## База и миграции

Из корня репозитория, когда заполнен `.env`:

```powershell
make migrate-up
```

Откат: `make migrate-down`.

Если `DATABASE_URL` нет, адрес для локального процесса собирается из `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS` и `DB_NAME`. По умолчанию база `cashapp` на `localhost:5432`, пользователь и пароль `postgres`. Redis: `REDIS_ADDR` (`localhost:6379`), `REDIS_DB` (`0`), необязательный `REDIS_PASSWORD`.

## Запуск

```powershell
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
$env:REDIS_ADDR = "localhost:6379"
cd homework12/ledger
go run ./cmd/ledger
```

При успешном старте процесс пишет, что подключился к PostgreSQL и Redis, затем `gRPC-сервер слушает 0.0.0.0:50051`.

Образ:

```powershell
docker build -f homework12/ledger/Dockerfile -t cashapp-ledger homework12/ledger
```
