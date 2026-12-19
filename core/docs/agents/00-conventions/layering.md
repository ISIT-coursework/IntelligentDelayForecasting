# Слои и правила зависимостей

## Уровни системы

```
                ┌─────────────────────────────────────────────┐
  HTTP/JSON ──► │ gateway (grpc-gateway mux, chi)             │  internal/platform/gateway
                └──────────────┬──────────────────────────────┘
                               │ gRPC (in-process bufconn)
                ┌──────────────▼──────────────────────────────┐
  gRPC ───────► │ grpcserver + интерсепторы                   │  internal/platform/grpcserver
                └──────────────┬──────────────────────────────┘
                               │ generated *Server interfaces
   Kafka ──────► ┌─────────────▼───────────┐
                 │ transport (grpc, kafka)  │  internal/modules/<m>/transport/...
                 └─────────────┬───────────┘
                 ┌─────────────▼───────────┐
                 │ app (use cases, ports)   │  internal/modules/<m>/app
                 └─────────────┬───────────┘
                 ┌─────────────▼───────────┐
                 │ domain                   │  internal/modules/<m>/domain
                 └──────────────────────────┘
                 ┌──────────────────────────┐
                 │ adapters (postgres, http,│  internal/modules/<m>/adapters/...
                 │ s3, clickhouse, kafka)   │  реализуют порты app
                 └──────────────────────────┘
  Композиция всего: internal/bootstrap (единственное место, где всё со всем связывается)
```

## Шаблон модуля

```
internal/modules/<m>/
├── domain/              # чистая модель
│   ├── <aggregate>.go   # агрегат: поля приватные, конструктор New..., методы-команды
│   ├── <vo>.go          # value objects (неизменяемые, валидация в конструкторе)
│   ├── state.go         # машины состояний (таблица переходов)
│   └── errors.go        # доменные ошибки: var ErrX = apperr.New(...)
├── app/
│   ├── ports.go         # интерфейсы: репозитории, внешние шлюзы, фасады других модулей
│   ├── dto.go           # входные/выходные структуры use case (без proto-типов)
│   ├── <command>.go     # один файл — один use case: type XHandler struct; func (h) Handle(ctx, XCommand) (XResult, error)
│   └── <query>.go       # запросы чтения
├── adapters/
│   ├── postgres/        # реализации репозиториев (pgx), SQL только здесь
│   └── <external>/      # HTTP-клиенты, S3, ClickHouse
├── transport/
│   ├── grpc/            # реализация сгенерированного XxxServiceServer, маппинг proto <-> app DTO
│   └── kafka/           # обработчики событий: decode -> app
├── facade/              # ПУБЛИЧНЫЙ API модуля для других модулей (интерфейс + DTO)
│   └── facade.go
└── module.go            # конструктор модуля: New(Deps) *Module; регистрация gRPC и consumers
```

Модули без доменной логики (например `analytics`) МОГУТ не иметь каталога `domain/`.

## Матрица импорта (НЕЛЬЗЯ нарушать)

| Пакет \ может импортировать | stdlib | `platform/*` | `gen/go/*` | свой `domain` | свой `app` | свой `adapters` | чужой `<m>/facade` | чужой модуль (иное) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `domain` | да | только `platform/apperr`, `platform/xid` | **нет** | — | нет | нет | нет | нет |
| `app` | да | `apperr`, `xid`, `clock`, `authctx`, `tx` (интерфейс) | **нет** | да | — | нет | да (через порт) | нет |
| `adapters/*` | да | да | только `gen/go/idf/events` (для кодирования событий) | да | да (порты/DTO) | — | нет | нет |
| `transport/grpc` | да | да | да | да (только типы/enum для маппинга) | да | нет | нет | нет |
| `transport/kafka` | да | да | `gen/go/idf/events` | нет | да | нет | нет | нет |
| `facade` | да | `xid` | нет | нет | нет | нет | — | нет |
| `module.go` | да | да | да | да | да | да | да | нет |
| `bootstrap` | да | да | да | — | — | — | да (связывает) | да (`module.go`) |

Пояснения:

- **Domain и app не знают о proto.** Маппинг proto ↔ DTO — только в `transport/grpc`. Это позволяет менять
  контракт без изменения доменной логики и тестировать use case без генерации.
- **Фасад** — единственный способ другого модуля что-то прочитать или запросить синхронно. Реализация фасада
  находится внутри модуля-владельца (обычно обёртка над query-обработчиками `app`) и подставляется в
  `bootstrap`. Потребитель объявляет **свой** порт в `app/ports.go` с нужным подмножеством методов
  (принцип «интерфейс у потребителя») — фасад ему удовлетворяет.
- **Модуль НЕ пишет в таблицы другого модуля** и не читает их SQL-ом. Исключение — только `analytics`,
  который читает ClickHouse-реплику всех модулей.
- **Межмодульные изменения состояния** — через события (outbox → Kafka → consumer). Синхронный вызов
  команды другого модуля запрещён. Единственные исключения описаны в [module-map.md](../01-system/module-map.md#исключения).

## Принудительная проверка (golangci-lint depguard)

`core/golang/.golangci.yml` ДОЛЖЕН содержать правила (фрагмент):

```yaml
linters:
  enable: [depguard]
  settings:
    depguard:
      rules:
        domain:
          files: ["**/internal/modules/*/domain/**"]
          allow:
            - $gostd
            - github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr
            - github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid
        app:
          files: ["**/internal/modules/*/app/**"]
          deny:
            - pkg: github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen
              desc: "app не знает о proto"
            - pkg: github.com/jackc/pgx
              desc: "SQL только в adapters/postgres"
            - pkg: github.com/twmb/franz-go
              desc: "Kafka только в transport/kafka и platform"
            - pkg: net/http
              desc: "HTTP только в adapters"
        advisory-no-tms:
          files: ["**/internal/modules/advisory/**"]
          deny:
            - pkg: github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision
              desc: "IM-07: рекомендации не имеют доступа к операциям ТМС"
```

Правило «только `<m>/facade` из чужого модуля» проверяется тестом архитектуры
`internal/bootstrap/architecture_test.go` (обход импортов через `go/packages`).

## Use case: каноническая форма

```go
// app/record_decision.go
type RecordDecisionCommand struct {
    Principal      authctx.Principal
    SituationID    xid.ID
    IdempotencyKey xid.ID
    PlanVersion    int64
    Kind           domain.DecisionKind
    // ...
}

type RecordDecisionResult struct {
    Decision  domain.DecisionView
    Operation *domain.OperationView
    Replayed  bool
}

type RecordDecisionHandler struct {
    tx         tx.Manager          // platform/tx: WithinTx(ctx, fn)
    decisions  DecisionRepository  // порт
    operations OperationRepository // порт
    situations SituationReader     // порт, удовлетворяется monitoring/facade
    trips      TripReader          // порт, удовлетворяется trip/facade
    events     EventPublisher      // порт, реализуется outbox
    audit      AuditWriter         // порт, реализуется audit
    submitter  OperationSubmitter  // порт: попытка отправки после коммита
    clock      clock.Clock
    ids        xid.Generator
}

func (h *RecordDecisionHandler) Handle(ctx context.Context, cmd RecordDecisionCommand) (RecordDecisionResult, error)
```

Порядок внутри `Handle` для команд ВСЕГДА такой:

1. Проверка роли не нужна (сделал интерсептор), **проверка области доступа к объекту — нужна** (через фасад/репозиторий).
2. Чтение и проверки, не требующие блокировок.
3. `tx.WithinTx`: загрузка агрегата с блокировкой (`SELECT … FOR UPDATE`), вызов доменного метода,
   сохранение, запись событий в outbox, запись аудита.
4. После коммита — побочные эффекты вне БД (сетевые вызовы), если use case их предполагает.
5. Возврат DTO.

## Где что проверяется

| Проверка | Слой | Механизм |
| --- | --- | --- |
| Структура и форматы полей запроса | gRPC-интерсептор | `ValidateAll()` из PGV → `validation_failed` |
| Аутентификация | gRPC-интерсептор | `Authenticator` → `Principal` в ctx |
| Роль для RPC | gRPC-интерсептор | `AccessRule` из proto-опции |
| Область доступа к объекту (участок) | `app` | `authctx.Principal.CanAccessDesk(deskID)`; нет доступа → `*_not_found` |
| Бизнес-инварианты | `domain` | Методы агрегатов возвращают доменные ошибки |
| Межполевые правила запроса (oneof ↔ kind) | `app` | Явная проверка в начале use case → `validation_failed` с полем |
| Уникальность, конкурентность | `adapters/postgres` + БД | Ограничения UNIQUE, `FOR UPDATE`, оптимистическая версия |
