# Структура каталога core

Отмечено: **[есть]** — уже создано; **[создать]** — создаётся при реализации; **[ген]** — генерируется,
руками не правится.

```
core/
├── Makefile                                   [есть]   tools, lint, test, build, proto-* (make -C core help)
├── .golangci.yml                             [есть]   линтеры Go для обоих модулей (linting.md)
├── .bin/                                      [ген]    инструменты из tools/, в .gitignore
├── tools/{proto,lint}/go.mod                  [есть]   закреплённые версии buf, protoc-gen-*, golangci-lint (директива tool)
├── contracts/                                 [есть]
│   ├── buf.yaml, buf.gen.yaml                 [есть]   buf.gen.yaml генерирует всё, кроме idf/telemetry
│   ├── buf.gen.telemetry.yaml                 [есть]   idf/telemetry → core/telemetry/gen
│   ├── vendor/                                [есть]   googleapis, protoc-gen-validate, openapiv2 options (офлайн)
│   ├── external/
│   │   └── tms-outbound.openapi.yaml          [есть]   исходящие запросы core -> ТМС (IF-01)
│   └── proto/idf/
│       ├── access/v1/access.proto             [есть]   Role, AccessRule, extension (idf.access.v1.access)
│       ├── observability/v1/observability.proto [есть] TraceRule, extension (idf.observability.v1.trace)
│       ├── telemetry/v1/                      [есть]   консоль правил телеметрии (отдельная генерация, D-25)
│       ├── api/v1/{error,openapi}.proto       [есть]   ErrorResponse, метаданные OpenAPI
│       ├── common/v1/common.proto             [есть]   PageRequest, SourceTime, TimeWindow, DataFreshness…
│       ├── identity/v1/                       [есть]   AuthService
│       ├── trip/v1/                           [есть]   TripService
│       ├── forecast/v1/                       [есть]   ForecastService
│       ├── monitoring/v1/                     [есть]   SituationService
│       ├── regulation/v1/                     [есть]   RegulationService
│       ├── advisory/v1/                       [есть]   AdvisoryService
│       ├── decision/v1/                       [есть]   DecisionService
│       ├── analytics/v1/                      [есть]   AnalyticsService
│       ├── integration/v1/                    [есть]   TmsIntegrationService, TelematicsIntegrationService
│       └── events/v1/                         [есть]   EventEnvelope и payload всех топиков
├── docs/                                      [есть]
├── typescript/                                [есть]   фронтенд: Yarn-workspace apps/web, libs/api
│                                                       (дерево — 07-frontend/workspace-layout.md)
├── deploy/                                    [создать]
│   ├── docker-compose.yaml                    стенд H1: core, postgres, kafka, clickhouse, peerdb, seaweedfs, qdrant, ml, rag, tms-simulator
│   ├── kafka/create-topics.sh
│   ├── clickhouse/init/*.sql                  001_views.sql (аналитика)
│   ├── clickhouse-otel/init/001_otel.sql      отдельный ClickHouse телеметрии: БД otel, пользователи
│   ├── otelcol/{agent.yaml,gateway.yaml,ruleset.idf.yaml}  двухуровневый Collector H1 (telemetry-pipeline.md)
│   ├── prometheus/{prometheus.yml,alerts.yaml}
│   ├── grafana/provisioning/                  источники и панели
│   ├── peerdb/mirror.sql
│   └── postgres/backup.sh, restore.sh         R-09, PH-10
└── golang/
    ├── go.mod, go.sum                         [есть]   module github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang
    ├── .golangci.yml                          [создать]
    ├── cmd/core/main.go                       [создать] подкоманды: serve | migrate | admin | import
    ├── configs/config.example.yaml            [создать] все параметры (S-06)
    ├── migrations/                            [создать] goose SQL: 0001_platform.sql, 0002_identity.sql, …
    │   └── embed.go
    ├── gen/
    │   ├── go/idf/...                         [ген]    *.pb.go, *_grpc.pb.go, *.pb.gw.go, *.pb.validate.go
    │   └── openapi/
    │       ├── idf.swagger.json               [ген]
    │       └── embed.go                       [есть]   go:embed спецификации (не удалять)
    ├── internal/
    │   ├── bootstrap/                         [создать] композиция: конфиг -> инфраструктура -> модули -> серверы -> воркеры
    │   │   ├── app.go                         Run(ctx, cfg) error
    │   │   ├── modules.go                     создание модулей и подстановка фасадов
    │   │   ├── workers.go                     регистрация фоновых задач и consumers
    │   │   └── architecture_test.go
    │   ├── platform/                          [создать] технические пакеты без бизнес-логики
    │   │   ├── apperr/                        модель ошибок
    │   │   ├── authctx/                       Principal в context
    │   │   ├── civil/                         Date без времени
    │   │   ├── clock/                         Clock, Fake
    │   │   ├── config/                        загрузка koanf, структура Config
    │   │   ├── xid/                           UUIDv7 ID и Generator
    │   │   ├── timeparse/                     ParseSourceTime
    │   │   ├── logger/                        slog, ctx-логгер, редактирование секретов
    │   │   ├── postgres/                      pgxpool, Querier из ctx
    │   │   ├── tx/                            Manager интерфейс + pgx-реализация
    │   │   ├── outbox/                        Writer (в tx), Relay (воркер)
    │   │   ├── inbox/                         дедупликация обработчиков
    │   │   ├── kafka/                         producer, consumer-группы, DLQ, конверт
    │   │   ├── grpcserver/                    сервер, интерсепторы, access policy registry
    │   │   ├── gateway/                       grpc-gateway mux, chi router, swagger, health
    │   │   ├── httpclient/                    базовый клиент с тайм-аутами, ретраями, метриками
    │   │   ├── s3/                            minio-клиент
    │   │   ├── clickhouse/                    клиент
    │   │   ├── runner/                        фоновые циклы с graceful shutdown
    │   │   ├── health/                        проверки зависимостей (S-08)
    │   │   ├── metrics/                       Prometheus, exemplars
    │   │   └── tracing/                       OTel SDK, otelslog, SetIDs, правило продолжения, ground truth (tracing.md)
    │   └── modules/                           [создать] по шаблону из layering.md
    │       ├── identity/  trip/  forecast/  monitoring/  regulation/
    │       ├── advisory/  decision/  analytics/  audit/  notification/
    └── test/
        ├── e2e/{import,forecast,tms,access,regulation}/   [создать] build tag e2e
        └── testdata/                                      фикстуры, демо-набор (S-07)
```

Вне `core`: [`.github/workflows/ci.yml`](../../../../.github/workflows/ci.yml) — CI ([ci.md](../00-conventions/ci.md)).
Веб-приложение диспетчера и аналитика — `core/typescript`
([07-frontend/workspace-layout.md](../07-frontend/workspace-layout.md)); подключаются к CI по контракту ci.md §4.

Модуль приоритизации телеметрии — отдельный Go-модуль `core/telemetry` ([раскладка](../06-telemetry-module/README.md#5-раскладка-кода-coretelemetry-отдельный-go-модуль)):
`go.mod` и `gen/` уже созданы, остальное — трек Т плана реализации.

## Правила размещения

- Новый технический пакет без бизнес-смысла → `internal/platform/<name>`. Он НЕ импортирует `modules`.
- Код, нужный двум модулям, но содержащий бизнес-смысл, — признак неверных границ: обсудить и
  зафиксировать в [decisions.md](decisions.md), а не класть в `platform`.
- Миграции — одна общая последовательность (`migrations/NNNN_<module>_<описание>.sql`), т. к. БД одна.
- Тестовые фейки портов лежат рядом с тестами (`*_test.go`), общие фейки платформы — `platform/<pkg>/<pkg>test`.
