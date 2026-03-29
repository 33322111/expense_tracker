# Expense Tracker (API-first, Microservices)

Проект состоит из 3 сервисов:

- `auth-service` (`:8081`) — регистрация, логин, текущий пользователь.
- `expense-service` (`:8082`) — CRUD расходов.
- `web` (`:8080`) — очень простой фронт + прокси к API.

## Что реализовано по требованиям

### 1.1
JWT-аутентификация + контроль доступа:
- `GET /v1/auth/me` защищён токеном.
- Все методы `expense-service` защищены токеном.

### 1.2
HTTP API с бизнес-CRUD:
- `POST /v1/expenses` (create)
- `GET /v1/expenses/{id}` (read)
- `PATCH /v1/expenses/{id}` (update)
- `DELETE /v1/expenses/{id}` (delete)

### 1.3
Тесты:
- unit: JWT, password hash.
- functional API: `auth-service`, `expense-service` через `httptest`.

### 1.4
Внешняя БД:
- PostgreSQL для `auth-service`.
- PostgreSQL для `expense-service`.

### 1.5
Версионируемые миграции:
- `db/auth/migrations/*.sql`
- `db/expense/migrations/*.sql`
- применяются автоматически при старте сервисов.

### 1.6
Схема БД отражается в код:
- `sqlc` генерирует типы и запросы из SQL.
- `go generate` выполняется в сборке и CI.
- CI валится, если generated-код не закоммичен (`git diff --exit-code`).

### 2.1
Логирование:
- структурированные HTTP-логи (`slog`) в сервисах.

### 2.2
Метрики:
- Prometheus endpoint `/metrics` в `auth-service` и `expense-service`.
- Дополнительно добавлены бизнес-метрики:
  - `expense_tracker_auth_service_business_registrations_total{result=...}`
  - `expense_tracker_auth_service_business_logins_total{result=...}`
  - `expense_tracker_auth_service_business_current_user_requests_total{result=...}`
  - `expense_tracker_expense_service_business_operations_total{operation=...,result=...}`
  - `expense_tracker_expense_service_business_created_amount_total`
  - `expense_tracker_expense_service_business_updated_amount_total`
  - `expense_tracker_expense_service_business_listed_items_total`

### 3.1
CI/CD:
- `.github/workflows/ci.yml` на каждый push/PR в `main/master`:
  - `go generate`
  - проверка diff generated-кода
  - `go test`
  - `go build`

### 3.2
Swagger:
- `auth-service`: `http://localhost:8081/docs`
- `expense-service`: `http://localhost:8082/docs`

## API-first и “без ручного добавления entity”

1. OpenAPI контракты:
- `api/auth.yaml`
- `api/expense.yaml`

2. Генерация API-кода:
- `internal/gen/authapi`
- `internal/gen/expenseapi`

3. SQL-first для entity/queries через `sqlc`:
- `internal/gen/authdb`
- `internal/gen/expensedb`

## Локальный запуск

1. Поднять БД:
```bash
docker compose up -d
```

2. (Опционально) скопировать переменные:
```bash
cp .env.example .env
```

3. Сгенерировать код и запустить сервисы (в разных терминалах):
```bash
make generate
make run-auth
make run-expense
make run-web
```

4. Открыть фронт:
- `http://localhost:8080`
