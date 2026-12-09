# Система аналитики личных трат

Микросервисы на Go для учёта трат и бюджетов. 
Google Таблица работает как интерфейс и ходит в HTTP API Gateway. 
Gateway проверяет JWT и вызывает Auth и Ledger по gRPC. 
Траты лежат в PostgreSQL, короткие ответы бюджетов и отчётов — в Redis.

```
Google Таблица --HTTP--> Gateway --gRPC--> Auth
                              |
                              +--gRPC--> Ledger --> PostgreSQL
                                              \--> Redis
```

Порты gRPC доступны только внутри сети Compose. Снаружи открыт HTTP Gateway.

## Состав

| Сервис | Что делает |
| --- | --- |
| Auth | регистрация, вход, выпуск JWT |
| Ledger | траты, месячные бюджеты, CSV, отчёты |
| Gateway | HTTP, проверка JWT, вызовы gRPC |
| `sheets/Code.gs` | меню в Google Таблице |
| `bruno/` | коллекция Bruno для проверки HTTP API |

Слои Ledger и Auth разделены: `domain` не знает про базу, `service` не знает про SQL и gRPC, 
репозиторий не применяет правила бюджета.

## Правила учёта

- Бюджет задаётся на категорию. Один и тот же лимит действует в каждом календарном месяце: траты сентября не съедают лимит октября.
- Категория без бюджета принимается без ограничения суммы.
- Трата разрешена, если после неё сумма месяца в копейках не больше лимита.
- Данные одного пользователя не видны другому: id берётся из JWT, а не из JSON.
- Отчёт за период показывает траты по категориям, лимит и процент `потрачено / лимит * 100`, плюс общий итог. Если период длиннее месяца, процент может быть больше 100: лимит месячный, а сумма в отчёте — за выбранные даты.
- CSV можно загрузить с заголовком на русском или английском. Разделитель — запятая или точка с запятой, как в банковской выгрузке. Строки проводятся по порядку, ошибки отдельных строк не отменяют уже принятые.

## Запуск

Нужны Docker и Docker Compose. Из каталога `final`:

```powershell
copy .env.example .env
docker compose up -d --build
```

Проверка:

```powershell
curl.exe http://localhost:8080/ping
```

В PowerShell нужна команда `curl.exe`: имя `curl` вызывает другой командлет.

Остановка: `docker compose --profile public down`. Том базы при этом сохраняется. Вместе с данными: `docker compose --profile public down -v`.

Перед публичным туннелем нужно поменять `JWT_SECRET` в `.env` и пересобрать контейнеры. Секрет из примера годится только для локальной проверки.

## Публичный адрес

Профиль `public` поднимает временный туннель Cloudflare. URL появляется в логе:

```powershell
docker compose --profile public up -d --build
docker compose logs tunnel
```

Строка вида `https://....trycloudflare.com` — это адрес API для Google Таблицы. Его нужно записать в свойство скрипта `API_URL`.

## API

Открытые маршруты: `GET /ping`, `POST /api/auth/register`, `POST /api/auth/login`.

Остальные ждут заголовок `Authorization: Bearer <token>`.

```powershell
curl.exe -X POST http://localhost:8080/api/auth/register -H "Content-Type: application/json" -d "{\"email\":\"demo@example.com\",\"password\":\"secret1\"}"
```

Дальше подставьте токен из ответа в переменную и вызывайте учёт:

```powershell
curl.exe -X POST http://localhost:8080/api/budgets -H "Authorization: Bearer TOKEN" -H "Content-Type: application/json" -d "{\"category\":\"еда\",\"limit\":5000}"
curl.exe -X POST http://localhost:8080/api/transactions -H "Authorization: Bearer TOKEN" -H "Content-Type: application/json" -d "{\"amount\":450,\"category\":\"еда\",\"description\":\"ланч\",\"date\":\"2025-09-10\"}"
curl.exe http://localhost:8080/api/transactions -H "Authorization: Bearer TOKEN"
curl.exe "http://localhost:8080/api/reports?from=2025-09-01&to=2025-09-30" -H "Authorization: Bearer TOKEN"
curl.exe -X POST http://localhost:8080/api/transactions/import -H "Authorization: Bearer TOKEN" -H "Content-Type: text/csv" --data-binary "@examples/transactions.csv"
curl.exe "http://localhost:8080/api/transactions/export?from=2025-09-01&to=2025-09-30" -H "Authorization: Bearer TOKEN"
```

Пример банковского файла с точкой с запятой: `examples/bank.csv`.

Ответы JSON приходят с `Content-Type: application/json; charset=utf-8`. Ошибка выглядит как `{"error":"..."}`.

| Ситуация | Код |
| --- | --- |
| нет или просрочен токен | 401 |
| неверные поля | 400 |
| email уже занят или превышен бюджет | 409 |
| сервис не успел за `REQUEST_TIMEOUT` | 504 |

Повторная регистрация того же email возвращает 409. Неверный пароль и неизвестный email отвечают одинаково, чтобы по ответу нельзя было понять, есть ли такой пользователь.

`http://localhost:8080` в браузере — это корень API, а не страница. Без токена Gateway отвечает «нужна авторизация». Живость сервиса видна по `http://localhost:8080/ping`.

## Bruno

Папка `bruno/` — коллекция [Bruno](https://www.usebruno.com/) в формате OpenCollection. Ею удобно вызывать API с токеном, не собирая `curl` вручную.

1. Поднимите стенд и зарегистрируйте пользователя, если его ещё нет: `demo@example.com`, пароль `secret1`. Эти значения уже стоят в окружении `local`.
2. В Bruno выберите Open Collection и укажите папку `final/bruno`.
3. Справа вверху включите окружение **local**. В нём адрес `http://localhost:8080`.
4. Запустите коллекцию целиком, сверху вниз.

Запрос «Вход» сохраняет JWT в переменную `token`. Следующие запросы подставляют его в заголовок `Authorization`. «Запрос без токена» специально идёт без авторизации и ждёт `401`. Если нажать «Трата» или «Отчёт» до входа, Gateway тоже ответит «нужна авторизация».

Коллекция проверяет `/ping`, вход, закрытый маршрут, бюджет, трату, список, отчёт за декабрь 2025 и импорт CSV. Категория в этих запросах — `bruno`, лимит 1000, поэтому повторный запуск не упирается в бюджет «еда».

Тот же набор можно прогнать из консоли, если установлен Bruno CLI:

```powershell
cd bruno
bru run --env local
```

## Google Таблица

1. Создайте таблицу и откройте Расширения → Apps Script.
2. Вставьте содержимое `sheets/Code.gs`.
3. В настройках проекта добавьте свойство скрипта `API_URL` — адрес Gateway.
4. Обновите таблицу. В меню «Финансы» выберите «Подготовить листы», затем «Регистрация» или «Войти».
5. Строки листа «Транзакции» и «Бюджеты» уходят в API пунктами «Отправить…». Статус `ok` означает, что строка уже принята и повторно не отправляется.
6. «Загрузить отчёт» спрашивает даты и заполняет лист «Отчёт». «Выгрузить траты на лист» забирает сохранённые транзакции обратно в таблицу.
7. Банковский CSV можно вставить на лист «Импорт» и отправить пунктом меню.

В окне Apps Script символы пароля отображаются открыто: так устроен стандартный `prompt`. Токен после входа хранится в свойствах пользователя таблицы.

## Тесты

Из каталога `final`, когда `go` есть в `PATH`:

```powershell
make test
```

Тесты сервисов не требуют базы: правила бюджета, разбор CSV и HTTP-коды проверяются на заглушках. PostgreSQL и Redis подключаются при запуске процессов.

Миграции накатываются при старте Auth и Ledger. Отдельная команда goose для стенда не нужна.

## Переменные

Их читает Compose из `.env`. Внутри сети базы доступны по именам `db` и `redis`.

| Переменная | Зачем |
| --- | --- |
| `JWT_SECRET` | общая подпись токена у Auth и Gateway |
| `JWT_TTL` | срок токена, по умолчанию 24h |
| `GATEWAY_PORT` | порт HTTP на хосте, внутри контейнера всегда 8080 |
| `REQUEST_TIMEOUT` | предел одного HTTP-запроса, по умолчанию 10s |
| `POSTGRES_*` | пользователь, пароль и база Ledger `cashapp` |

База Auth `authdb` создаётся скриптом `deploy/initdb` при первом запуске тома. Пароли в Ledger не попадают.
