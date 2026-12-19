# Процесс, подкоманды и конфигурация

## Бинарь `core`

| Подкоманда | Назначение |
| --- | --- |
| `core serve` | Основной режим: gRPC + HTTP-гейтвей + фоновые задачи (набор задаётся `workers.enabled`) |
| `core migrate up \| down 1 \| status` | Миграции goose из встроенных SQL. `serve` миграции НЕ применяет |
| `core admin create-desk --code --name` | Создать участок |
| `core admin create-user --login --name --role dispatcher\|analyst [--desk CODE ...] [--tz Europe/Moscow]` | Пароль читается из stdin (без эха); печатает id |
| `core admin set-password --login` | Смена пароля (stdin) |
| `core admin disable-user --login` | Блокировка; все сеансы закрываются |
| `core admin create-api-key --name --role tms_integration\|telematics_integration` | Печатает ключ ОДИН раз; хранится SHA-256 |
| `core admin revoke-api-key --id` | Отзыв ключа |
| `core import trips --file plans.json` | Импорт пакета `PublishTripPlansRequest` (JSON) через тот же use case, source=`import:<file>` |
| `core import demo` | Загрузка синтетического набора: участки, пользователи demo, получатели, рейсы, регламенты (S-07) |
| `core version` | Версия, git-коммит, время сборки (S-01; задаются `-ldflags`) |

Один образ, разные роли процессов: на стенде H1 запускается один `core serve` со всеми воркерами.
Для масштабирования МОЖНО запустить `core serve` с `http.enabled=false` и подмножеством воркеров.

## Порядок запуска `serve`

1. Загрузка конфигурации (YAML `--config`, затем env `IDF_*`), валидация; ошибка → выход с кодом 2.
2. Логгер, метрики, трассировка.
3. Подключения: PostgreSQL (пинг, проверка `goose` версии = последней встроенной, иначе выход —
   «примените миграции»), Kafka (метаданные топиков), S3 (бакет существует), ClickHouse (лениво — не блокирует старт).
4. Создание модулей (`bootstrap/modules.go`), подстановка фасадов.
5. gRPC-сервер: регистрация сервисов → построение реестра политик доступа (fail fast) → старт на `grpc.addr`
   и на in-process `bufconn`.
6. HTTP: grpc-gateway через клиентское соединение к `bufconn` + служебные маршруты; старт на `http.addr`.
7. Восстановление (R-08): `decision` переводит операции `SENDING` → `UNKNOWN` (source=SYSTEM,
   reason=`restart_recovery`) и планирует сверку.
8. Фоновые задачи и consumers ([background-jobs.md](../04-infrastructure/background-jobs.md)).
9. `readyz` начинает отвечать 200.

## Остановка

SIGTERM/SIGINT → `readyz` = 503 → остановка приёма HTTP (`http.Server.Shutdown`) и gRPC (`GracefulStop`)
→ отмена контекста воркеров → ожидание (≤ `shutdown.timeout`) → коммит офсетов → закрытие пулов.

## Служебные HTTP-маршруты (не из proto)

| Маршрут | Ответ |
| --- | --- |
| `GET /healthz` | 200 `{"status":"ok"}` — процесс жив |
| `GET /readyz` | 200/503 + статус зависимостей: `postgres`, `kafka`, `s3`, `prediction`, `rag`, `tms`, `clickhouse` (S-08). 503 только если недоступен `postgres` |
| `GET /metrics` | Prometheus (на `metrics.addr`, отдельный порт) |
| `GET /swagger/` | Swagger UI (если `swagger.enabled`) |
| `GET /openapi/idf.swagger.json` | Спецификация из `gen/openapi` |

## Конфигурация

Файл `configs/config.example.yaml` — полный шаблон; каждый ключ ниже ДОЛЖЕН в нём быть. Переопределение
переменной окружения: путь в верхнем регистре, `.` → `__`, префикс `IDF_`:
`forecast.risk_threshold` → `IDF_FORECAST__RISK_THRESHOLD`. Секреты (помечены 🔒) задаются ТОЛЬКО env.

```yaml
app:
  env: local                    # local | stand | production
  default_time_zone: Europe/Moscow

http:
  enabled: true
  addr: ":8080"
  read_header_timeout: 2s
  read_timeout: 30s             # загрузка регламента 10 МиБ base64
  write_timeout: 30s            # рекомендация до 15 с
  idle_timeout: 60s
  body_limit_bytes: 15728640    # 15 МиБ (10 МиБ файла в base64 + JSON)
  cors:
    allowed_origins: ["http://localhost:3000"]
  request_timeouts:             # серверный дедлайн на RPC (переопределения)
    default: 5s
    "/idf.advisory.v1.AdvisoryService/CreateRecommendation": 20s
    "/idf.advisory.v1.AdvisoryService/AskRegulations": 20s
    "/idf.integration.v1.TmsIntegrationService/PublishTripPlans": 120s
    "/idf.regulation.v1.RegulationService/UploadVersion": 30s

grpc:
  addr: "127.0.0.1:9090"        # внутренний; наружу не публикуется
  max_recv_bytes: 15728640

metrics:
  addr: ":9100"

swagger:
  enabled: true

shutdown:
  timeout: 20s

postgres:
  dsn: ""                       # 🔒 IDF_POSTGRES__DSN
  max_conns: 20
  statement_timeout: 5s

kafka:
  brokers: ["kafka:9092"]
  client_id: core
  sasl: {mechanism: "", username: "", password: ""}   # 🔒 password
  consumer:
    session_timeout: 30s
    max_retries_before_dlq: 5
    retry_backoff: [1s, 5s, 30s]

s3:
  endpoint: "seaweedfs:8333"
  access_key: ""                # 🔒
  secret_key: ""                # 🔒
  use_ssl: false
  bucket_regulations: idf-regulations

clickhouse:
  dsn: ""                       # 🔒
  query_timeout: 5s

identity:
  session_ttl: 12h
  session_idle_timeout: 2h
  password_min_length: 10
  login_rate_limit: {attempts: 10, window: 10m}

trip:
  freshness_stale_after: 15m    # R-07
  snapshot:
    position_min_interval: 5m
    scheduled_interval: 15m
    manual_cooldown: 60s
  positions_retention: 720h

forecast:
  mode: http_bridge             # http_bridge | kafka
  risk_threshold: 0.53          # включительно
  accepted_model_versions: ["v2"]
  feature_set_version: "visit-features/v1"
  event_code: visit_arrival_after_planned_eta
  request_ttl: 2m
  trip_assessment:
    method: none                # none | max_visit_probability
  bridge:
    base_url: "http://prediction:8001"
    timeout: 2s
    max_attempts: 3
    concurrency: 4

monitoring:
  open_threshold: 25
  close_threshold: 15
  levels: {critical: 80, high: 50, medium: 25}
  rules:
    high_delay_risk:            {weight: 50}
    prediction_unavailable:     {weight: 20}
    stale_data:                 {weight: 15}
    operation_unknown_outcome:  {weight: 60}
    operation_rejected:         {weight: 40}
    plan_changed:               {weight: 10, within: 30m}
    reception_window_soon:      {weight: 25, within: 2h}
    slot_not_confirmed:         {weight: 10}
  rescore_interval: 1m

regulation:
  max_file_bytes: 10485760
  allowed_formats: [pdf, docx, xml, markdown]
  index_timeout: 10m            # INDEXING дольше — INDEX_FAILED(index_timeout)
  max_index_attempts: 3

advisory:
  rag_base_url: "http://rag:8000"
  answer_timeout: 14s           # P-04 15 с с запасом
  search_timeout: 3s
  default_top_k: 5
  default_question_template: >-
    Какие действия предписывает регламент получателя при риске опоздания к плановому времени
    прибытия? Укажи условия и сроки уведомления и переноса.

decision:
  submit_inline_timeout: 5s
  tms:
    base_url: "http://tms-simulator:8090"
    api_key: ""                 # 🔒
    request_timeout: 10s
    max_submit_attempts: 3      # только для гарантированно не доставленных
    reconcile_backoff: [10s, 30s, 1m, 5m, 15m]
    reconcile_max_attempts: 20
    pending_reconcile_interval: 1m

analytics:
  max_period_days: 366

notification:
  enabled: false
  telegram:
    bot_token: ""               # 🔒
    chat_ids_by_desk: {}        # desk_code -> chat_id
  min_priority: high

workers:
  enabled: [outbox_relay, consumers, forecast_bridge, tms_dispatcher, tms_reconciler,
            snapshot_scheduler, prediction_expiry, situation_rescorer, index_watchdog,
            session_cleanup, notification]

logger:
  level: info
  format: json

tracing:
  enabled: false
  endpoint: "otel-collector:4317"
```

Правила валидации конфигурации при старте: пороги в [0;1]; `close_threshold < open_threshold`;
длительности > 0; `forecast.mode=http_bridge` ⇒ `forecast.bridge.base_url` не пуст; при
`app.env != local` обязательны все 🔒-значения кроме `notification.telegram.bot_token` при `notification.enabled=false`.
