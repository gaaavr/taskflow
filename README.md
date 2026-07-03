# TaskFlow — сервис управления задачами с командной работой и историей изменений

REST API для управления задачами в командах: ролевая модель, аудит изменений,
сложные аналитические SQL-запросы, кеширование, метрики и защита от сбоев.

Реализация по техническому заданию. Стек: **Go, MySQL, Redis, Docker + Docker Compose**.

## Архитектура

Приложение разбито на однонаправленные слои — зависимости всегда «сверху вниз»:

```
HTTP-обработчики (internal/api/http/handler)   ← парсинг запроса, коды ответов
        │
Middleware (internal/api/middleware)           ← JWT-auth, rate limit, метрики
        │
Сервисный слой (internal/services/*)           ← бизнес-логика, права, кеш, circuit breaker
        │
Слой доступа к данным / store (internal/store) ← репозитории, SQL через билдеры squirrel
        │
Транспорт БД/кеша (internal/storage, store/redis) ← пул соединений MySQL, клиент Redis
```

Такой подход повторяет структуру внутренних сервисов (по образцу `decider` /
`safedeal-order-aggregator`): HTTP-ручки → сервисный слой → слой БД с запросами
через специальные билдеры (`Masterminds/squirrel`).

```
cmd/taskflow/            — точка входа, wiring зависимостей, graceful shutdown
internal/
  api/http/              — сервер (gin), маршруты
  api/http/handler/      — обработчики: auth, team, task, analytics, health
  api/middleware/        — auth (JWT), ratelimit (100 rpm), metrics
  config/                — конфиг: defaults → YAML → ENV
  models/                — доменные сущности, доменные ошибки, фильтры
  services/auth/         — регистрация/логин, выпуск JWT
  services/team/         — команды, приглашения (circuit breaker email)
  services/task/         — задачи, кеш списка, аудит изменений, аналитика
  store/mysql/           — репозитории + 3 сложных SQL (билдеры squirrel)
  store/redis/           — кеш
  storage/mysql/         — пул соединений MySQL (sqlx, connection pooling)
  clients/emailmock/     — мок внешнего email-сервиса + circuit breaker
  metrics/observer/      — хелпер метрик исходящих вызовов
  prometheus/            — метрики: запросы, ошибки, время ответа, внешние вызовы
  pkg/jwt, pkg/password  — JWT (HS256), bcrypt
db/mysql/init.sql        — схема БД (6 таблиц, связи, индексы)
docs/                    — сгенерированная Swagger-спецификация
```

## Быстрый старт (Docker Compose)

```bash
make env          # создать .env из .env.example
make up           # поднять taskflow + mysql + redis (init.sql применится сам)
make logs         # смотреть логи
# сервис слушает http://localhost:8080, метрики — http://localhost:8080/metrics
make down         # остановить
```

## Локальный запуск

Нужны запущенные MySQL и Redis (параметры — через переменные окружения):

```bash
mysql < db/mysql/init.sql   # накатить схему
make run                    # go run ./cmd/taskflow
```

## Конфигурация

Только через переменные окружения (у каждой есть разумный `envDefault`, см.
`internal/config/config.go`). Локально удобно держать их в `.env` (`make env`).
Полный список — в `.env.example`.

## API

Базовый префикс — `/api/v1`. Защищённые ручки требуют заголовок
`Authorization: Bearer <token>`.

| Метод | Путь | Описание |
|-------|------|----------|
| POST | `/api/v1/register` | Регистрация, возвращает JWT |
| POST | `/api/v1/login` | Аутентификация, возвращает JWT |
| POST | `/api/v1/teams` | Создать команду (стать owner) |
| GET | `/api/v1/teams` | Команды, где пользователь состоит |
| POST | `/api/v1/teams/{id}/invite` | Пригласить (только owner/admin) |
| POST | `/api/v1/tasks` | Создать задачу (только член команды) |
| GET | `/api/v1/tasks?team_id=&status=&assignee_id=&limit=&offset=` | Список с фильтрами и пагинацией |
| PUT | `/api/v1/tasks/{id}` | Обновить задачу (проверка прав) |
| GET | `/api/v1/tasks/{id}/history` | История изменений задачи |
| GET | `/api/v1/analytics/team-stats` | Запрос «а»: JOIN 3+ таблиц + агрегация |
| GET | `/api/v1/analytics/top-creators?top=3` | Запрос «б»: оконная функция |
| GET | `/api/v1/analytics/integrity-issues` | Запрос «в»: условие по связанным таблицам |
| GET | `/health` | Liveness |
| GET | `/metrics` | Prometheus |
| GET | `/swagger/index.html` | Swagger UI |

Интерактивная документация — Swagger UI на `http://localhost:8080/swagger/index.html`.
Спецификация лежит в `docs/` и перегенерируется через `make swag`.

### Примеры

```bash
# Регистрация
curl -s -X POST localhost:8080/api/v1/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","password":"secret1","name":"Owner"}'

TOKEN=$(curl -s -X POST localhost:8080/api/v1/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","password":"secret1"}' | jq -r .token)

# Команда
curl -s -X POST localhost:8080/api/v1/teams \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Backend"}'

# Приглашение (по id или email)
curl -s -X POST localhost:8080/api/v1/teams/1/invite \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"email":"dev@example.com","role":"member"}'

# Задача
curl -s -X POST localhost:8080/api/v1/tasks \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"team_id":1,"title":"Настроить CI","status":"todo"}'

# Список задач (кешируется в Redis на 5 минут)
curl -s "localhost:8080/api/v1/tasks?team_id=1&status=todo&limit=20&offset=0" \
  -H "Authorization: Bearer $TOKEN"

# Обновление (пишет историю по каждому изменённому полю)
curl -s -X PUT localhost:8080/api/v1/tasks/1 \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"status":"done"}'

curl -s localhost:8080/api/v1/tasks/1/history -H "Authorization: Bearer $TOKEN"
```

## Схема БД

6 таблиц с внешними ключами (`db/mysql/init.sql`): `users`, `teams`,
`team_members` (M:N + роль), `tasks`, `task_history` (аудит), `task_comments`.
Индексы подобраны под запросы: `tasks(team_id, status)`, `tasks(assignee_id)`,
`tasks(team_id, created_at)`, `task_history(task_id, changed_at)`,
`team_members(user_id)` и др.

## Сложные SQL (обязательные по ТЗ)

Все три собраны билдерами `squirrel` в `internal/store/mysql/analytics.go`:

- **а)** `GetTeamStats` — для каждой команды: название, число участников и число
  задач `done` за 7 дней. `LEFT JOIN` 3 таблиц + агрегация с `COUNT(DISTINCT CASE ...)`.
- **б)** `GetTopCreators` — топ-N создателей задач в каждой команде за месяц.
  Подзапрос с оконной функцией `ROW_NUMBER() OVER (PARTITION BY team ORDER BY count DESC)`.
- **в)** `GetIntegrityIssues` — задачи, где `assignee` не состоит в команде задачи.
  Условие по связанным таблицам через `NOT EXISTS`.

## Оптимизация (по ТЗ)

- **Кеш Redis** — список задач команды, TTL 5 мин. Инвалидация версионная: при
  изменении задач версия команды инкрементится, старые ключи истекают по TTL
  (без `SCAN`). См. `internal/services/task/cache.go`.
- **Индексы MySQL** — определены в `init.sql` под фильтры и аналитику.
- **Connection pooling** — `SetMaxOpenConns/SetMaxIdleConns/SetConnMaxLifetime`
  в `internal/storage/mysql/db.go`.
- **Пагинация на уровне БД** — `LIMIT/OFFSET` в билдере `ListTasks`.

## Дополнительные пункты (по ТЗ)

- **Circuit breaker** (`sony/gobreaker`) вокруг мок email-сервиса приглашений —
  при серии сбоев цепь размыкается и клиент быстро отдаёт ошибку.
- **Rate limiting** — 100 запросов/мин на пользователя (`golang.org/x/time/rate`),
  ключ — id пользователя (для публичных ручек — IP).
- **Graceful shutdown** — по `SIGINT/SIGTERM` сервер завершает активные запросы.
- **Prometheus-метрики** — количество запросов, ошибок, время ответа, длительность
  и ошибки исходящих вызовов (mysql/redis/email).
- **Конфигурация** — через переменные окружения (`envDefault` + `.env`).

## Тестирование

```bash
make test-unit          # unit-тесты (бизнес-логика), без Docker
make test-integration   # интеграционные тесты store-слоя (testcontainers + MySQL)
make cover              # покрытие по services/store
```

- **Unit** — сервисы `auth`/`team`/`task`, `pkg/jwt`, `pkg/password`, circuit breaker.
  Критические методы (регистрация, логин, права на задачи, приглашения) покрыты на 85–100%.
- **Интеграционные** — `internal/store/mysql/integration_test.go` поднимает MySQL в
  контейнере, накатывает `init.sql` и проверяет репозитории и все три сложных запроса.
  Требуют Docker; пропускаются при `-short`.

## Метрики

`GET /metrics` (Prometheus): `taskflow_requests_total`, `taskflow_request_errors_total`,
`taskflow_response_time_seconds`, `taskflow_rate_limited_total`,
`taskflow_external_call_duration_seconds`, `taskflow_external_call_errors_total`.
