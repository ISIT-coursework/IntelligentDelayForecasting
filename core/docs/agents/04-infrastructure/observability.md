# Наблюдаемость

## Корреляция (S-03)

| Идентификатор | Где возникает | Куда передаётся |
| --- | --- | --- |
| `request_id` | HTTP `X-Request-ID` или генерация в интерсепторе | лог каждого запроса, `ErrorResponse.request_id`, заголовок ответа, `X-Request-ID` во внешние HTTP |
| `correlation_id` | `situation_id`, как только он известен; иначе id команды/входящего события | лог (`correlation_id`), `EventEnvelope.correlation_id`, `audit_entries.correlation_id` |
| `causation_id` | event_id причины | `EventEnvelope.causation_id` |
| `trace_id`, `span_id` | OpenTelemetry SDK ([tracing.md](tracing.md)) | лог (`trace_id`, `span_id`), OTLP-журналы, заголовки `traceparent` (HTTP, gRPC metadata, Kafka, `outbox_messages.headers`), exemplars метрик |

Цепочка «прогноз → ситуация → рекомендация → решение → операция → результат» восстанавливается запросом
`audit_entries WHERE correlation_id = :situation_id`, логами с тем же `correlation_id` и трассировками
с атрибутом `idf.correlation_id` (Grafana, панель «Ситуация»). Трассировки, распавшиеся по границе 20 с,
связаны span links ([tracing.md](tracing.md) §4). Конвейер и хранилище — [telemetry-pipeline.md](telemetry-pipeline.md).

## Логи

JSON `slog`: `ts, level, msg, service=core, version, request_id, correlation_id, rpc|job|consumer, principal_id,
duration_ms, error`. Запрещённые поля — см. [security.md](security.md).

## Метрики Prometheus (минимальный набор)

| Метрика | Тип | Метки |
| --- | --- | --- |
| `idf_grpc_requests_total`, `idf_grpc_request_duration_seconds` | counter, histogram | method, code |
| `idf_http_client_requests_total`, `idf_http_client_duration_seconds` | counter, histogram | target (tms, prediction, rag, telegram), code |
| `idf_outbox_pending`, `idf_outbox_lag_seconds` | gauge | |
| `idf_kafka_consumer_lag` | gauge | group, topic |
| `idf_kafka_dlq_total` | counter | topic |
| `idf_forecast_results_total` | counter | outcome (accepted, rejected_stale, rejected_invalid, failed) |
| `idf_tms_operations_state_total` | counter | kind, to_state |
| `idf_tms_operations_unknown` | gauge | |
| `idf_advisory_recommendations_total`, `idf_advisory_latency_seconds` | counter, histogram | status |
| `idf_ingest_items_total` | counter | kind, result |
| `idf_job_runs_total`, `idf_job_duration_seconds` | counter, histogram | job, result |
| `idf_telemetry_sdk_dropped_total` | counter | signal (spans, logs) |
| `idf_ground_truth_dropped_total` | counter | — (только стенд эксперимента) |

Гистограммы длительности — бакеты `0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30` с (под P-01…P-10).

## Диагностика зависимостей (S-08)

`GET /readyz` возвращает:

```json
{"status":"ready","checks":{
  "postgres":{"status":"up","latency_ms":2},
  "kafka":{"status":"up"},
  "s3":{"status":"up"},
  "prediction":{"status":"down","error":"timeout"},
  "rag":{"status":"up"},
  "tms":{"status":"up"},
  "clickhouse":{"status":"up","lag_seconds":12},
  "otelcol_agent":{"status":"up"}
}}
```

Проверки выполняются фоном раз в 15 с (кэш), а не на каждый запрос. 503 — только при `postgres = down`.
`otelcol_agent` проверяется по `health_check` (`otelcol-agent:13133`); его недоступность на готовность не влияет.
В ответе есть `instance` (hostname) и `role` (`api`/`worker`) — экземпляры различимы за балансировщиком.

## Версия сборки (S-01)

`-ldflags "-X …/internal/platform/buildinfo.Version=… -X …Commit=… -X …BuiltAt=…"`; выводится в
`core version`, в каждом логе (`version`) и в метрике `idf_build_info{version,commit}`.
