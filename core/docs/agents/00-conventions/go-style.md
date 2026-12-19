# Стиль Go-кода

Версия Go — из `core/golang/go.mod` (1.26). Форматирование — `gofmt`/`goimports`. Линтер —
`golangci-lint` v2 с конфигурацией `core/golang/.golangci.yml`.

## Общие правила

- Нет глобального изменяемого состояния. Нет `init()` с побочными эффектами (кроме регистрации метрик).
- Все зависимости передаются через конструкторы; конструктор проверяет nil и возвращает ошибку,
  а не паникует (паника допустима только в `bootstrap` при ошибке программиста).
- Первый параметр функций с вводом-выводом — `ctx context.Context`. Контекст не сохраняется в структурах.
- Экспортируются только типы и функции, используемые за пределами пакета.
- Имена пакетов — существительные в единственном числе, без подчёркиваний: `trip`, `postgres`, `outbox`.
- Один use case — один файл в `app/`. Имя файла = snake_case имени команды: `record_decision.go`.

## Идентификаторы — `internal/platform/xid`

```go
type ID [16]byte                   // обёртка над uuid.UUID
func Parse(s string) (ID, error)   // ошибка -> validation_failed на уровне transport
type Generator interface{ New() ID } // UUIDv7; в тестах — детерминированный
```

- Внешние идентификаторы (`external_trip_id` и т. п.) — `string`, не `xid.ID`.
- Идентификаторы в доменных типах — именованные: `type TripID = xid.ID` НЕ используется; используется
  `xid.ID` и понятные имена полей (`TripID xid.ID`). Это осознанное упрощение.

## Время — `internal/platform/clock`

```go
type Clock interface{ Now() time.Time } // всегда UTC
```

- `time.Now()` в коде модулей ЗАПРЕЩЁН (проверяется линтером `forbidigo`).
- В БД — `timestamptz`; при чтении — `.UTC()`.
- Внешнее время парсится функцией `platform/timeparse.ParseSourceTime(value, defaultZone) (SourceTime, error)`:
  строка ISO 8601 обязана содержать смещение; иначе ошибка `invalid_time_format`.
  `SourceTime{UTC time.Time; Zone string; Raw string}`.
- Даты без времени (период действия регламента) — `civil.Date` (`platform/civil`), сравнение по календарю.

## Ошибки — `internal/platform/apperr`

```go
type Kind uint8
const (
    KindInvalid        Kind = iota + 1 // 400 validation_failed / доменный код
    KindUnauthenticated                // 401
    KindForbidden                      // 403
    KindNotFound                       // 404
    KindConflict                       // 409
    KindPrecondition                   // 409 (недопустимый переход состояния)
    KindTooLarge                       // 413
    KindUnavailable                    // 503
    KindTimeout                        // 504
    KindInternal                       // 500
)

type Error struct {
    Kind     Kind
    Code     string            // snake_case, из error-catalog.md
    Message  string            // для пользователя, на русском
    Fields   []FieldViolation  // для validation_failed
    Metadata map[string]any    // безопасные данные (current_plan_version и т. п.)
    cause    error             // не показывается клиенту
}

func New(kind Kind, code, message string) *Error
func (e *Error) With(meta map[string]any) *Error   // копия с метаданными
func (e *Error) Wrap(cause error) *Error           // копия с причиной
```

- Доменные ошибки объявляются переменными в `domain/errors.go` и сравниваются `errors.Is` по `Code`.
- Ошибки инфраструктуры оборачиваются `fmt.Errorf("load trip %s: %w", id, err)`; на границе transport
  всё, что не `*apperr.Error`, становится `internal` с логированием причины.
- Нельзя возвращать клиенту текст ошибок БД, SQL, URL внутренних сервисов, стек.
- Маппинг Kind → gRPC → HTTP — в [error-catalog.md](../02-contracts/error-catalog.md).

## Логирование

- `log/slog`, JSON. Логгер достаётся из ctx: `logger.From(ctx)`; интерсепторы кладут в него
  `request_id`, `rpc`, `principal_id`, а use case добавляет `situation_id` как `correlation_id` (S-03).
- Уровни: `Debug` — детали; `Info` — смена состояния бизнес-объекта; `Warn` — ожидаемые сбои внешних систем;
  `Error` — нарушение инварианта или неожиданная ошибка.
- Только методы с контекстом (`InfoContext(ctx, …)` и т. п., `sloglint context: all`): из ctx берутся `trace_id`
  и `span_id`; запись уходит и в stdout, и в OTLP ([tracing.md](../04-infrastructure/tracing.md) §8).
- `Error` — только сбой, требующий разбора: такие записи и спаны попадают в класс P0 отбора телеметрии.
- ЗАПРЕЩЕНО логировать: пароли, токены, API-ключи, заголовок `Authorization`, содержимое регламентов,
  тексты ответов LLM целиком, координаты вне контекста отладки (IM-10).

## Конкурентность

- Горутины запускаются только через `platform/runner` (группа с отменой и ожиданием при остановке).
- Каждый фоновый цикл обязан завершаться по `ctx.Done()` в пределах `shutdown.timeout`.

## SQL

- Только параметризованные запросы pgx. Конкатенация пользовательских строк в SQL запрещена.
- Имена таблиц — с префиксом модуля (`trip_`, `decision_`…); см. [postgres.md](../04-infrastructure/postgres.md).
- Пагинация — keyset по `(sort_key, id)`; курсор — base64url(JSON{"k":…, "id":…}); OFFSET запрещён.
