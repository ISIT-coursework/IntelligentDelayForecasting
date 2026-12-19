# События и Kafka

Схемы — `core/contracts/proto/idf/events/v1/*.proto`. Кодирование — protojson (`UseProtoNames: true`,
enum строками) конверта `EventEnvelope` с `payload` типа `google.protobuf.Any` (D-10).

## Топики

| Топик | Ключ | Производитель | Потребители (consumer group) | Payload | Внешний контракт |
| --- | --- | --- | --- | --- | --- |
| `idf.trip.events.v1` | `trip_id` | core/trip | `core.forecast.trip-events`, `core.monitoring.trip-events` | `TripPlanAccepted`, `TripSnapshotCreated`, `VisitFactRecorded` | нет |
| `idf.forecast.prediction-requests.v1` | `visit_id` | core/forecast | `core.forecast.bridge` (режим `http_bridge`) **или** сервис prediction (режим `kafka`) | `VisitPredictionRequested` | **да** |
| `idf.forecast.prediction-results.v1` | `visit_id` | мост core или prediction | `core.forecast.results` | `VisitPredictionProduced` | **да** |
| `idf.forecast.events.v1` | `trip_id` | core/forecast | `core.monitoring.forecast-events` | `VisitPredictionAccepted`, `VisitPredictionUnavailable` | нет |
| `idf.regulation.index-requests.v1` | `version_id` | core/regulation | сервис indexing | `RegulationIndexRequested` | **да** |
| `idf.regulation.index-results.v1` | `version_id` | сервис indexing | `core.regulation.index-results` | `RegulationIndexCompleted` | **да** |
| `idf.regulation.events.v1` | `document_id` | core/regulation | сервис indexing (метки статуса фрагментов) | `RegulationVersionPublished`, `RegulationVersionWithdrawn` | **да** |
| `idf.decision.events.v1` | `situation_id` | core/decision | `core.monitoring.decision-events`, `core.trip.decision-events`, `core.notification.decision-events` | `DecisionRecorded`, `TmsOperationStateChanged` | нет |
| `idf.monitoring.events.v1` | `situation_id` | core/monitoring | `core.notification.monitoring-events` | `SituationOpened`, `SituationPriorityChanged`, `SituationClosed` | нет |
| `<topic>.dlq` | исходный | платформа | — (разбор вручную) | исходное сообщение + заголовки ошибки | нет |

Параметры топиков на стенде: 6 партиций (предел параллелизма потребителей роли `worker`), RF=1 (один брокер), `retention.ms` = 7 дней, `cleanup.policy=delete`.
Топики создаются скриптом `deploy/kafka/create-topics.sh`; `auto.create.topics.enable=false`.

## Конверт

```json
{
  "event_id": "0193f0c4-6a8e-7b1e-9d0e-2b6c8a7d1f00",
  "event_type": "idf.events.v1.VisitPredictionRequested",
  "aggregate_type": "visit",
  "aggregate_id": "0193f0c4-…",
  "aggregate_version": 0,
  "occurred_at": "2026-12-19T10:15:00Z",
  "correlation_id": "0193f0c4-… (situation_id или id команды)",
  "causation_id": "0193f0c4-… (event_id причины)",
  "producer": "core",
  "payload": {
    "@type": "type.googleapis.com/idf.events.v1.VisitPredictionRequested",
    "request_id": "…", "snapshot_id": "…", "trip_id": "…", "visit_id": "…",
    "plan_version": 3, "feature_set_version": "visit-features/v1",
    "features": {"trip_id": "AEIBK2026418", "visit_id": "visit-01", "recipient_id": "CMHEXPUNMB", "…": "…"},
    "requested_at": "…", "expires_at": "…"
  }
}
```

Заголовки Kafka: `x-event-id`, `x-event-type`, `x-correlation-id`, `content-type: application/json`,
`traceparent` и `tracestate` (W3C Trace Context контекста, в котором событие записано в outbox; отсутствуют,
если трассировка выключена). Потребители продолжают трассировку по правилу продолжения
([tracing.md](../04-infrastructure/tracing.md) §4); Python-сервисы обязаны поступать так же.

## Гарантии

### Производство (core)

- Событие записывается в `outbox_messages` **в транзакции** изменения состояния (D-08).
- `outbox_relay` публикует в порядке `created_at` с `acks=all`, идемпотентным продюсером; один активный
  relay на кластер (advisory lock PostgreSQL). Гарантия — **at-least-once**, порядок внутри ключа сохраняется.
- Подробно — [transactions-outbox-inbox.md](../04-infrastructure/transactions-outbox-inbox.md).

### Потребление (core)

- Обработчик выполняется в транзакции, в которой первым делом вставляется
  `inbox_messages(consumer, event_id)`; конфликт = дубликат → коммит офсета без действий (R-04).
- Офсет коммитится **после** коммита транзакции.
- Ошибки:
  - **декодирование / неизвестный `event_type` / нарушение схемы** → сразу в `<topic>.dlq`, офсет коммитится;
  - **временная** (`apperr.KindUnavailable`, ошибки сети/БД) → повтор с `kafka.consumer.retry_backoff`,
    после `max_retries_before_dlq` → DLQ;
  - **доменная** (`KindInvalid/Precondition/NotFound`) → обработчик сам решает: большинство таких событий
    фиксируется как «проигнорировано» с логом `Warn` и метрикой, без DLQ (например поздний прогноз).
- Обработчики ОБЯЗАНЫ быть идемпотентными и не зависеть от порядка между разными ключами.

### Внешние участники (prediction, indexing)

- Результат обязан вернуть `request_id` / `job_id` без изменений.
- Повторная публикация одного результата допустима (core дедуплицирует по `event_id` и по
  `request_id`/`job_id` + `attempt`).
- Сервис prediction в режиме `kafka` ДОЛЖЕН пропускать запросы с `expires_at < now`.

## Эволюция схем

- Только добавление полей; переименование/удаление — новый тип события или топик `*.v2`.
- `buf breaking` охватывает `idf/events`.
- Потребитель игнорирует неизвестные поля (`DiscardUnknown: true` при разборе событий — в отличие от API).

## Код

```go
// platform/kafka
type Message struct { Topic, Key string; Envelope *eventsv1.EventEnvelope }
type Handler func(ctx context.Context, env *eventsv1.EventEnvelope, payload proto.Message) error
func (c *ConsumerGroup) Handle(eventType string, h Handler)   // маршрутизация по event_type

// platform/outbox
type Writer interface {
    // Добавляет событие в outbox текущей транзакции (tx из ctx). Ошибка, если транзакции нет.
    Add(ctx context.Context, topic, key string, payload proto.Message, meta Meta) error
}
type Meta struct{ AggregateType string; AggregateID xid.ID; AggregateVersion int64; CorrelationID, CausationID string }
```

Порт модуля `EventPublisher` в `app/ports.go` объявляется в терминах модуля (например
`PublishSnapshotCreated(ctx, SnapshotCreated)`), а адаптер в `adapters/events` мапит DTO в proto и вызывает
`outbox.Writer`. Так `app` не зависит от proto.
