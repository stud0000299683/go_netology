# Gateway

HTTP-слой на порту `8080`. При старте `main` читает `LEDGER_ADDR` (в Compose это `ledger:50051`, локально — `localhost:50051`) и создаёт gRPC-клиент. Адрес без схемы набирается как `passthrough`: встроенный DNS-резолвер gRPC не дожидается ответа от DNS Docker. В журнал пишется `Gateway подключён к Ledger, LEDGER_ADDR=...`. Обработчики вызывают только этот клиент: к PostgreSQL и Redis Gateway не подключается.

`GET /ping` отвечает `pong`. Образ собирается из каталога модуля: `docker build -f homework12/gateway/Dockerfile -t cashapp-gateway homework12/gateway`.

Контракты бюджетов, транзакций, отчёта и пакетного импорта прежние. Ошибки gRPC переводятся так: `InvalidArgument` — `400`, `FailedPrecondition` и `Aborted` — `409 {"error":"budget exceeded"}`, `DeadlineExceeded` — `504 {"error":"request timeout"}`, прочие — `500`.

`POST /api/transactions/bulk?workers=4` для каждого элемента вызывает `AddTransaction`. Без `workers` берётся 4. Ошибки отдельных элементов попадают в сводку, ответ остаётся `200`. Отмена или таймаут запроса дают `504`.

Таймаут по умолчанию — 2 секунды, middleware стоит на всех маршрутах. Переменная `REQUEST_TIMEOUT` меняет его, например `$env:REQUEST_TIMEOUT="50ms"`. Контекст с этим таймаутом уходит в gRPC-вызов.

```powershell
$env:LEDGER_ADDR = "localhost:50051"
cd homework12/gateway
go run .
```

Проверка из корня репозитория описана в `README.md`. Публикация стенда на виртуальную машину — в `README_DEPLOY.md`.
