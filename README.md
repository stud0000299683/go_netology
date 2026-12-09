# go_netology

Итоговый проект «Система аналитики личных трат» лежит в каталоге [final](final/README.md): Auth, Ledger, Gateway, JWT и Google Таблица.

Homework 12: Ledger слушает gRPC, Gateway ходит в него как клиент. Домен, репозитории и наружные HTTP-контракты те же, что в задании 11. Задания 2–11 лежат в папках `homework2`–`homework11`.

Нужен Go 1.26 или новее, Docker Compose, GNU Make и [Goose](https://github.com/pressly/goose). Для `make proto` ещё нужен `protoc` и плагины `protoc-gen-go`, `protoc-gen-go-grpc`.

## Переменные окружения

Скопируйте пример и при необходимости поправьте значения:

```powershell
cp .env.example .env
```

| Переменная | Где читается | Пример |
| --- | --- | --- |
| `DATABASE_URL` | Goose на хосте, `make migrate-up` | `postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable` |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | контейнер `db` и DSN Ledger внутри Compose | `postgres` / `postgres` / `cashapp` |
| `POSTGRES_PORT` | проброс PostgreSQL на хост | `5432` |
| `LEDGER_PORT` | порт gRPC в контейнере Ledger | `50051` |
| `LEDGER_ADDR` | Gateway, адрес Ledger | `ledger:50051` в Compose, `localhost:50051` при локальном `go run` |
| `REDIS_ADDR`, `REDIS_DB` | кеш Ledger | `redis:6379`, `0` |
| `GATEWAY_PORT` | проброс HTTP на хост | `8080` |
| `REQUEST_TIMEOUT` | таймаут одного HTTP-запроса | `2s` |

`docker-compose.yml` подставляет эти переменные. Внутри сети Compose Ledger получает `DATABASE_URL` с хостом `db`, а не `localhost`: Goose на хосте и процесс в контейнере смотрят на одну базу с разных адресов. Порт `50051` наружу не публикуется.

Redis остаётся в стенде: слой сервиса Ledger по-прежнему открывает кеш при старте.

## Запуск

```powershell
cp .env.example .env     # заполнить значения
make migrate-up          # применить миграции к локальной БД/compose
make compose-up          # поднять db + gateway + ledger
# проверки:
curl http://localhost:8080/ping
curl http://localhost:8080/api/transactions
```

`make migrate-up` сначала поднимает `db` и ждёт `pg_isready`. `make compose-up` собирает образы и запускает `db`, `redis`, `ledger` и `gateway`.

В логе Ledger есть строка `gRPC-сервер слушает 0.0.0.0:50051`. В логе Gateway — `Gateway подключён к Ledger, LEDGER_ADDR=ledger:50051`.

Остановка: `make compose-down`. Том базы при этом сохраняется. Вместе с данными: `docker compose down -v`.

Поток логов Gateway и PostgreSQL: `make logs`.

## Сборка и тесты

```powershell
make build
make test
```

`make build` кладёт бинари в `bin/gateway` и `bin/ledger`. `make test` запускает `go test ./...` в модулях Gateway и Ledger.

Локально, без Compose, после миграций:

```powershell
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
$env:REDIS_ADDR = "localhost:6379"
$env:LEDGER_PORT = "50051"
cd homework12/ledger
go run ./cmd/ledger
```

Во втором терминале:

```powershell
$env:LEDGER_ADDR = "localhost:50051"
cd homework12/gateway
go run .
```

## gRPC

Контракт: `proto/ledger/v1/ledger.proto`. Рядом лежит `google/protobuf/empty.proto`, чтобы команде `protoc` хватало `-I ./proto`.

Код генерируется в каждый модуль отдельно, лишний Go-модуль для protobuf не заводится. Импорт Ledger — `ledger/ledger/v1`, импорт Gateway — `gateway/ledger/v1`.

```powershell
make proto
```

Это те же команды:

```powershell
protoc -I ./proto \
  --go_out=./homework12/ledger --go_opt=paths=source_relative \
  --go-grpc_out=./homework12/ledger --go-grpc_opt=paths=source_relative \
  proto/ledger/v1/ledger.proto

protoc -I ./proto \
  --go_out=./homework12/gateway --go_opt=paths=source_relative \
  --go-grpc_out=./homework12/gateway --go-grpc_opt=paths=source_relative \
  proto/ledger/v1/ledger.proto
```

Плагины:

```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

Методы `LedgerService`: `AddTransaction`, `ListTransactions`, `SetBudget`, `ListBudgets`, `GetReportSummary`.

Ledger сопоставляет ошибки так:

- невалидные данные — `InvalidArgument`;
- превышен бюджет — `FailedPrecondition`;
- сбой хранилища — `Internal`.

Gateway переводит коды gRPC в HTTP:

- `InvalidArgument` — `400`;
- `FailedPrecondition` и `Aborted` — `409` и `{"error":"budget exceeded"}`;
- `DeadlineExceeded` — `504` и `{"error":"request timeout"}`;
- остальные — `500`.

`POST /api/transactions/bulk` по-прежнему принимает массив и отвечает сводкой `200`. Отдельного RPC для пакета нет: Gateway вызывает `AddTransaction` пулом воркеров. Число воркеров задаёт query-параметр `workers`, по умолчанию 4, не больше 32.

## Эндпоинты

- `GET /ping` — `pong`
- `POST /api/budgets` — создать или обновить бюджет, ответ `201`
- `GET /api/budgets` — список бюджетов, ответ `200` или `[]`
- `POST /api/transactions` — создать расход, ответ `201`; неверные данные — `400`; превышение лимита — `409` и `{"error":"budget exceeded"}`
- `GET /api/transactions` — список расходов, ответ `200` или `[]`
- `GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` — суммы по категориям, объект `{ "еда": 450 }`
- `POST /api/transactions/bulk?workers=4` — пакетный импорт, ответ `200` со сводкой даже если часть элементов отклонена

Ответы идут с заголовком `Content-Type: application/json; charset=utf-8`. Таймаут запроса по умолчанию — 2 секунды (`REQUEST_TIMEOUT`). Если обработчик не успел, клиент получает `504`.

## Примеры

```powershell
curl http://localhost:8080/ping
curl -X POST http://localhost:8080/api/budgets -H "Content-Type: application/json" -d "{\"category\":\"еда\",\"limit\":5000}"
curl -X POST http://localhost:8080/api/transactions -H "Content-Type: application/json" -d "{\"amount\":450,\"category\":\"еда\",\"description\":\"ланч\",\"date\":\"2025-09-10\"}"
curl http://localhost:8080/api/budgets
curl http://localhost:8080/api/transactions
curl "http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30"
curl -X POST "http://localhost:8080/api/transactions/bulk?workers=4" -H "Content-Type: application/json" -d "[{\"amount\":450,\"category\":\"еда\",\"description\":\"ланч\",\"date\":\"2025-09-10\"},{\"amount\":0,\"category\":\"еда\",\"description\":\"пусто\",\"date\":\"2025-09-10\"}]"
```

Некорректные `from` или `to` дают `400`. Если даты перепутаны местами, тоже `400` и `{"error":"to is before from"}`.

Чек-лист публикации на виртуальную машину: `homework12/gateway/README_DEPLOY.md`.
