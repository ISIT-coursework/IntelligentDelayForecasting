# Трассировка и журналы (OpenTelemetry)

Нормативная спецификация распределённой трассировки КГП: что, где и как создаёт спаны и записи журнала,
как передаётся контекст и какие признаки получают данные для отбора в Collector. Конвейер после
приложений — [telemetry-pipeline.md](telemetry-pipeline.md), отбор и вытеснение —
[../06-telemetry-module/](../06-telemetry-module/README.md).

## 1. Цели и границы

| Цель | Как достигается |
| --- | --- |
| Восстановить путь любого значимого запроса через core, Kafka, prediction, rag, indexing | W3C Trace Context во всех переходах (HTTP, gRPC, Kafka, outbox) |
| Отличать ожидание БД от ожидания соединения (пример из НИР) | Спаны `pgxpool.acquire` и запросов pgx |
| Найти всё по ситуации, даже если цепочка распалась на несколько трассировок | Атрибут `idf.correlation_id` = `situation_id` + span links между трассировками |
| Дать Collector признаки значимости заранее | `idf.critical`, `idf.slow`, статус ERROR по единым правилам (раздел 7) |
| Не потерять журналы, нужные для разбора | Журналы через OTLP с `trace_id`/`span_id`, наследуют приоритет трассировки |
| Проверять полноту на стенде ВКР | Независимый журнал ожидаемых спанов (раздел 11) |

Трассировка — диагностическое средство. Бизнес-логика НИКОГДА не зависит от трассировки, а сбой
экспорта телеметрии не влияет на обработку запросов.

## 2. SDK в core (`internal/platform/tracing`)

```go
type Providers struct {
    Tracer  trace.TracerProvider
    Logger  log.LoggerProvider
    Shutdown func(ctx context.Context) error // сброс буферов при остановке, ≤ shutdown.timeout/2
}
func Setup(ctx context.Context, cfg config.Tracing, bi buildinfo.Info) (Providers, error)
```

| Параметр | Значение |
| --- | --- |
| Resource | `service.name=core`, `service.version=<buildinfo.Version>`, `service.instance.id=<hostname>`, `deployment.environment.name=<app.env>`, `idf.build.commit` |
| Экспорт | OTLP/gRPC на `tracing.endpoint` (`otelcol-agent:4317`), без TLS во внутренней сети, gzip |
| Span processor | `BatchSpanProcessor`: очередь `tracing.batch.max_queue` (8192), пакет 512, тайм-аут 1 с |
| Log processor | `BatchProcessor` для журналов, те же размеры |
| Sampler | `ParentBased(root = AlwaysOn)` по умолчанию; для эксперимента П2 — `ParentBased(TraceIDRatioBased(ratio))` |
| Propagator | `TraceContext` + `Baggage` (baggage не используется для данных, только пропускается) |
| `tracing.enabled=false` | noop-провайдеры; журналы — только stdout |

Головной отбор в core выключен: все спаны уходят в Collector, а решение о сохранении принимает процессор
приоритизации. Переполнение очереди SDK означает потерю — она видна по метрике
`idf_telemetry_sdk_dropped_total{signal}` (счётчик в обёртке экспортёра).

## 3. Передача контекста

```mermaid
flowchart LR
  B[Браузер / ТМС] -- traceparent не доверяется --> H[HTTP :8080 otelhttp]
  H -- traceparent в metadata --> G[gRPC server otelgrpc]
  G --> UC[use case] --> PG[(pgx: acquire, query)]
  UC -- traceparent в outbox_messages.headers --> OB[(outbox)]
  OB --> R[relay: publish] -- Kafka headers traceparent --> C[consumer: process]
  C --> UC2[use case] --> EXT[HTTP-клиенты: ML, RAG, ТМС] -- traceparent --> PY[prediction / rag / ТМС]
```

| Переход | Механизм | Правило |
| --- | --- | --- |
| Внешний HTTP → core | `otelhttp.NewHandler` на chi | Входящий `traceparent` **не становится родителем**: новый корень + span link на присланный контекст (`WithPublicEndpointFn`). Исключение — источники из `tracing.trusted_parent_cidrs` |
| Гейтвей → gRPC (bufconn) | `runtime.WithMetadata`: `propagation.TraceContext{}.Inject` в metadata | Клиентский спан на bufconn НЕ создаётся (лишний уровень) |
| gRPC server | `grpc.StatsHandler(otelgrpc.NewServerHandler())` | Имя спана — полное имя метода |
| Use case → PostgreSQL | `otelpgx` tracer в `pgxpool.Config.ConnConfig.Tracer` | Спаны `pgxpool.acquire` и запросов; SQL без аргументов |
| Транзакция → outbox | `outbox.Writer.Add` пишет `traceparent`/`tracestate` текущего спана в `headers` | Обязательно; пустой контекст — без заголовков |
| relay → Kafka | заголовки записи Kafka `traceparent`, `tracestate` из `headers` | Producer-спан `publish {topic}` — правило продолжения (раздел 4) |
| Kafka → consumer | извлечь из заголовков записи | Consumer-спан `process {topic}` — правило продолжения |
| core → ML/RAG/ТМС/мессенджер | `otelhttp.NewTransport` в `platform/httpclient` | Клиентский спан, инъекция `traceparent` |
| Python-сервисы | OpenTelemetry Python (раздел 10) | Обязаны извлекать и передавать контекст |

## 4. Границы трассировок и правило продолжения

Процессор приоритизации принимает решение по группе TraceID через `decision_wait` (30 с) после первого
полученного элемента. Трассировка, которая длится дольше, будет разорвана окном. Поэтому:

1. **Длительность одной трассировки ≤ `tracing.max_trace_duration` (20 с).** Работа, которая может
   длиться дольше, начинает новую трассировку со ссылкой (span link) на исходную.
2. **Правило продолжения** для асинхронных переходов (relay, consumer, фоновая повторная обработка):
   если `now − момент записи исходного контекста ≤ tracing.continue_within` (10 с) — спан становится
   дочерним; иначе — новый корень с link на исходный контекст и атрибутом `idf.link.reason`
   (`async_delay`, `scheduled`, `retry`, `reconcile`).
3. Независимо от трассировок, ВСЕ спаны одной цепочки ситуации несут `idf.correlation_id`.

| Цепочка | Трассировки |
| --- | --- |
| `RecordDecision` | Одна: HTTP → gRPC → транзакция → одна синхронная попытка отправки в ТМС (≤ `submit_inline_timeout` 5 с) → outbox |
| Повторная отправка и сверка операции ТМС (`tms_dispatcher`, `tms_reconciler`) | Новый корень на операцию, link на `decision_operations.trace_parent`, `idf.link.reason=retry`/`reconcile` |
| Снимок → запрос прогноза → мост → ML → результат → `VisitPredictionAccepted` → пересчёт ситуации | Одна трассировка (секунды), если все переходы укладываются в `continue_within` |
| Истечение запроса прогноза (`prediction_expiry`) | Корень задачи, link на контекст запроса |
| Загрузка регламента → `RegulationIndexRequested` | Трассировка HTTP заканчивается публикацией события |
| Индексация в Python (до 120 с) | Сервис indexing начинает корень с link (`async_delay`); длинную работу дробит на трассировки по этапам ≤ 20 с |
| `RegulationIndexCompleted` → core | Продолжение контекста indexing по правилу продолжения |
| Плановые задачи (`snapshot_scheduler`, `situation_rescorer`, `index_watchdog`, …) | Корень `job {name}` только если пачка непуста; дочерние `job {name} item` |

`decision_operations.trace_parent` (`text NOT NULL DEFAULT ''`) — `traceparent` спана, в котором
создана операция ([postgres.md](postgres.md)).

## 5. Каталог спанов core

| Спан | Kind | Где создаётся | Обязательные атрибуты |
| --- | --- | --- | --- |
| `{METHOD} {http.route}` | SERVER | otelhttp; имя и `http.route` уточняет гейтвей по `runtime.HTTPPathPattern` | `http.request.method`, `http.route`, `http.response.status_code`, `idf.request_id` |
| `idf.<pkg>.v1.<Service>/<Method>` | SERVER | otelgrpc | `rpc.*` (semconv), `idf.critical`, `idf.slow`, `idf.principal.role`, `idf.error.code` при ошибке |
| `pgxpool.acquire`, `query …` | CLIENT | otelpgx | `db.system.name=postgresql`, `db.operation.name`, `db.collection.name` |
| `publish {topic}` | PRODUCER | outbox relay (по сообщению) | `messaging.system=kafka`, `messaging.destination.name`, `messaging.message.id`=event_id, `idf.event_type`, `idf.outbox.age_ms` |
| `process {topic}` | CONSUMER | обработчик Kafka | то же + `messaging.consumer.group.name`, `idf.inbox.duplicate` |
| `{METHOD}` | CLIENT | httpclient (otelhttp transport) | `http.request.method`, `server.address`, `url.template`, `http.response.status_code`, `idf.peer` (`tms`, `prediction`, `rag`, `telegram`) |
| `s3 {Operation}` | CLIENT | обёртка minio | `idf.peer=s3`, `aws.s3.bucket`, размер объекта |
| `clickhouse {report}` | CLIENT | analytics adapter | `db.system.name=clickhouse`, `idf.report` |
| `job {name}` / `job {name} item` | INTERNAL | runner | `idf.job.name`, `idf.job.batch_size`, идентификаторы объекта |
| `tms.submit`, `tms.lookup` | INTERNAL | decision adapter вокруг HTTP-вызова | `idf.operation_id`, `idf.tms.outcome`, `idf.tms.attempt` |
| `forecast.bridge.predict` | INTERNAL | мост прогноза | `idf.visit_id`, `idf.forecast.request_id`, `idf.model_version` (из ответа) |
| `advisory.rag.answer` | INTERNAL | advisory adapter | `idf.recommendation.status`, число ссылок до/после фильтра |

Прикладные use case собственных спанов НЕ создают (их покрывают серверные, consumer- и job-спаны).
Исключения — строки таблицы с kind INTERNAL. Новые спаны добавляются в эту таблицу в том же PR.

## 6. Атрибуты `idf.*`

| Атрибут | Тип | Где ставится |
| --- | --- | --- |
| `idf.request_id` | string | HTTP/gRPC серверные спаны |
| `idf.correlation_id` | string | Все спаны, где известна ситуация (`situation_id`), иначе id команды/события |
| `idf.situation_id`, `idf.trip_id`, `idf.visit_id`, `idf.decision_id`, `idf.operation_id`, `idf.recommendation_id`, `idf.document_id`, `idf.version_id`, `idf.snapshot_id` | string (UUID) | `tracing.SetIDs(ctx, …)` в transport/app; только внутренние UUID |
| `idf.principal.role` | string | интерсептор `traceattrs` |
| `idf.critical` | bool | из `(idf.observability.v1.trace)`; job/consumer-спаны `tms_dispatcher`, `tms_reconciler`, `PublishOperationUpdates`-обработка — `true` |
| `idf.slow` | bool | интерсептор `traceattrs` после обработки; job item — по `tracing.default_slow_threshold` |
| `idf.error.code` | string | код `apperr` при ошибке |
| `idf.link.reason` | string | корни с link (раздел 4) |
| `idf.tms.outcome` | string | `accepted`, `pending`, `confirmed`, `rejected`, `unknown`, `not_delivered`, `not_found` |

**Запрещено** в атрибутах, событиях спанов и журналах: токены, API-ключи, пароли, логины, заголовок
`Authorization`, тела запросов и ответов, текст вопросов и ответов LLM, текст регламентов, координаты,
данные водителя, аргументы SQL, URL с query. Внешние идентификаторы (`external_trip_id`) — разрешены
только в журналах уровня INFO и выше без персональных данных. Проверка — тест на сценариях e2e
(раздел 12) и `attributes/redact` в Collector как вторая линия.

Метки Prometheus-метрик НЕ содержат идентификаторов объектов, `trace_id` и `request_id` (связь — через exemplars).

## 7. Статус спана (вход класса P0)

Статус ERROR означает **сбой**, требующий разбора. Ожидаемые бизнес-исходы ошибкой не являются.

| Ситуация | Статус |
| --- | --- |
| gRPC `Unknown`, `Internal`, `Unavailable`, `DeadlineExceeded`, `DataLoss`, `Unimplemented` | ERROR |
| gRPC `InvalidArgument`, `NotFound`, `AlreadyExists`, `PermissionDenied`, `Unauthenticated`, `FailedPrecondition`, `Aborted`, `ResourceExhausted` | Unset + `idf.error.code` |
| HTTP-клиент: сетевая ошибка, тайм-аут, 5xx | ERROR |
| HTTP-клиент: 4xx (включая 404 сверки ТМС) | Unset |
| Операция ТМС: исход неизвестен (`unknown`) | ERROR на `tms.submit` |
| Операция ТМС: `rejected` | Unset, `idf.tms.outcome=rejected` |
| Прогноз недоступен (ошибка ML) | ERROR на клиентском спане ML; `AcceptPredictionResult` — Unset |
| Обработчик Kafka вернул ошибку (будет повтор) / отправка в DLQ | ERROR (+ событие спана `dlq`) |
| Паника (recovery) | ERROR + событие `exception` |

Журналы: `Error` пишется только при сбое (то же правило), бизнес-отказы — `Info`/`Warn`. Иначе класс P0
переполняется ожидаемыми событиями.

## 8. Журналы

- `logger` строит fan-out `slog.Handler`: JSON в stdout (как раньше) + `otelslog` bridge в `LoggerProvider`.
- Всегда `…Context(ctx, …)`-методы (`sloglint` с `context: all`) — иначе запись теряет `trace_id`/`span_id`.
- В stdout-JSON добавляются поля `trace_id`, `span_id`.
- Каждая запись получает `log.record.uid` (UUIDv7) — уникальный идентификатор события для проверки
  полноты журналов (Kлог).
- Соответствие уровней: `Debug→5`, `Info→9`, `Warn→13`, `Error→17` (SeverityNumber).
- Маскирование секретов выполняется ДО fan-out ([security.md](security.md)).

## 9. Метрики и связь с трассировками

Метрики остаются в Prometheus (pull `/metrics`). Гистограммы длительности (`idf_grpc_request_duration_seconds`,
`idf_http_client_duration_seconds`, `idf_job_duration_seconds`) пишутся с exemplar `{trace_id}` для
сэмплированного спана; Prometheus запускается с `--enable-feature=exemplar-storage`. В Grafana из точки
графика открывается трассировка.

## 10. Требования к Python-сервисам (prediction, rag, indexing)

| Требование | Реализация |
| --- | --- |
| Приём и передача W3C Trace Context | `opentelemetry-instrumentation-fastapi`, `-httpx`/`-requests`, инструментирование Kafka-клиента |
| Экспорт OTLP в `otelcol-agent:4317` | `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME` = `prediction`/`rag`/`indexing` |
| Журналы с trace_id | `opentelemetry-instrumentation-logging` + OTLP log exporter |
| Правило продолжения и ≤ 20 с на трассировку | Как в разделе 4; indexing дробит работу по этапам |
| Статус ERROR только для сбоев | Как в разделе 7 |
| Спаны RAG | `rag.retrieve` (top_k, число фрагментов), `gen_ai.chat` (semconv `gen_ai.*`: модель, токены) — без текста промпта и ответа |
| Спаны prediction | `predict` с `model_version`, вероятностью — без координат |

## 11. Независимый журнал ожидаемых спанов (стенд ВКР)

Для расчёта Kзн и Kлог нужен состав запроса, зарегистрированный ДО конвейера отбора (НИР, раздел 3.5).

```yaml
tracing:
  ground_truth:
    enabled: false                        # true только на стенде эксперимента
    path: /var/lib/idf/ground-truth/core.jsonl
```

При `enabled=true` регистрируется дополнительный `SpanProcessor` и `LogProcessor`, которые в `OnEnd`/`OnEmit`
синхронно с буферизацией пишут JSONL (до экспортёра и независимо от его успеха):

```json
{"kind":"span","trace_id":"…","span_id":"…","parent_span_id":"…","name":"…","start":"…","end":"…","status":"ERROR","critical":true,"slow":false}
{"kind":"log","trace_id":"…","span_id":"…","uid":"0193…","severity":17}
```

Запись в файл не должна блокировать обработку: очередь 64k, переполнение — счётчик
`idf_ground_truth_dropped_total` и признание прогона недействительным.
Сверку выполняет `telverify` ([../06-telemetry-module/verification.md](../06-telemetry-module/verification.md)).

## 12. Тесты (обязательные)

| Тест | Проверка |
| --- | --- |
| `tracing/propagation_test` | HTTP → gateway → gRPC: одна трассировка, серверный gRPC-спан — потомок HTTP-спана; клиентского bufconn-спана нет |
| `tracing/edge_test` | Присланный извне `traceparent` даёт новый корень + link |
| `outbox/trace_test` | `Writer.Add` сохраняет `traceparent`; relay ставит заголовки; consumer продолжает трассировку при возрасте ≤ 10 с и делает link при большем (fake clock) |
| `decision/trace_test` | Повторная отправка и сверка — новые корни с link на `trace_parent` |
| `grpcserver/traceattrs_test` | `idf.critical` из опции, `idf.slow` по порогу, статус по таблице раздела 7 |
| `tracing/redaction_test` | e2e-сценарии со `SpanRecorder`: ни один атрибут не содержит известных тестовых секретов, координат и текстов LLM |
| `logger/otel_test` | Запись в ctx спана получает `trace_id`, `span_id`, `log.record.uid`, верный SeverityNumber |

Используется `sdk/trace/tracetest.SpanRecorder` и `sdk/log/logtest`; Collector в unit/integration-тестах не нужен.
