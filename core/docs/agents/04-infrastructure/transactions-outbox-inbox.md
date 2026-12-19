# Транзакции, outbox и inbox

## Менеджер транзакций (`platform/tx`)

```go
type Manager interface {
    // Выполняет fn в транзакции. Если в ctx уже есть транзакция — использует её (вложенность без savepoint).
    WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// platform/postgres
type Querier interface { Exec(...); Query(...); QueryRow(...); CopyFrom(...) } // pgx
func QuerierFrom(ctx context.Context, pool *pgxpool.Pool) Querier // tx из ctx или pool
```

- Уровень изоляции — `READ COMMITTED`; корректность обеспечивается `SELECT … FOR UPDATE` агрегата и
  UNIQUE-ограничениями. `SERIALIZABLE` не используется.
- Ошибка `fn` или паника → ROLLBACK. Ошибки сериализации/дедлока (`40001`, `40P01`) → до 3 повторов `fn`
  целиком (поэтому `fn` не делает сетевых вызовов).
- Длительность транзакции ограничена `postgres.statement_timeout` на каждый запрос; сетевые вызовы в транзакции
  ЗАПРЕЩЕНЫ (линт-ревью).
- Репозитории получают `Querier` из ctx — им не важно, есть ли транзакция.
- Нарушение UNIQUE маппится адаптером в доменную ошибку (например `decision_one_active_op` → `operation_in_progress`).

## Outbox (`platform/outbox`)

### Запись

`Writer.Add(ctx, topic, key, payload, meta)`:
1. Требует транзакцию в ctx (иначе ошибка программиста → panic в тестах, `internal` в проде).
2. Строит `EventEnvelope` (event_id = UUIDv7, occurred_at = clock.Now(), producer = "core", payload = Any).
3. `headers` = `{"traceparent": …, "tracestate": …}` текущего спана ctx (пропагатор W3C), если он валиден.
4. `INSERT INTO outbox_messages(id, topic, message_key, event_type, envelope, headers, created_at, next_attempt_at)`.

Relay для каждого сообщения создаёт producer-спан `publish {topic}`: дочерний к контексту из `headers`, если
`now − created_at ≤ tracing.continue_within`, иначе корень с link (`idf.link.reason=async_delay`); заголовки
`traceparent`/`tracestate` записи Kafka берутся из `headers` ([tracing.md](tracing.md) §3–4).

### Relay (воркер `outbox_relay`)

```
loop каждые 200 мс (или сразу после пачки, если она была полной):
  если не держим advisory lock 'idf.outbox_relay' -> pg_try_advisory_lock; нет -> sleep 5 с
  BEGIN
  SELECT … FROM outbox_messages
    WHERE published_at IS NULL AND next_attempt_at <= now()
    ORDER BY created_at, id LIMIT 200 FOR UPDATE SKIP LOCKED
  produce батчем (franz-go, acks=all, idempotent producer), дождаться подтверждений
  успешные -> published_at = now()
  неуспешные -> attempts+1, next_attempt_at = now() + backoff(attempts) (1с,2с,5с,15с,60с, далее 60с), last_error
  COMMIT
```

- Порядок внутри ключа: сообщение не публикуется, если более раннее сообщение с тем же `message_key` в том же
  топике не опубликовано (проверка в выборке: пропускать ключи с неуспешными ранними сообщениями).
- Очистка: опубликованные старше 7 дней удаляются ежедневно (`outbox_cleanup` в составе relay).
- Метрики: `idf_outbox_pending`, `idf_outbox_published_total{topic}`, `idf_outbox_publish_errors_total{topic}`,
  `idf_outbox_lag_seconds` (возраст самого старого неопубликованного).

## Inbox (`platform/inbox`)

```go
type Inbox interface {
    // В транзакции ctx: вставляет (consumer, event_id). false — событие уже обработано.
    Claim(ctx context.Context, consumer string, eventID xid.ID) (bool, error)
}
```

Шаблон обработчика Kafka:

```go
func (h *Handler) Handle(ctx context.Context, env *eventsv1.EventEnvelope, p proto.Message) error {
    return h.tx.WithinTx(ctx, func(ctx context.Context) error {
        ok, err := h.inbox.Claim(ctx, "core.monitoring.forecast-events", eventID(env))
        if err != nil || !ok { return err }
        return h.app.OnPredictionAccepted(ctx, toDTO(p))
    })
}
```

Очистка inbox — записи старше 30 дней (retention Kafka 7 дней + запас).

## Идемпотентность входящих HTTP-сообщений

| Вход | Ключ | Таблица |
| --- | --- | --- |
| Планы ТМС, факты, телеметрия | `(source, event_id)` | `trip_inbound_events` (телеметрия — `trip_positions` PK) |
| Обратные статусы ТМС | `(source, event_id)` | `decision_inbound_updates` |
| RecordDecision | `(decided_by, idempotency_key)` + `payload_sha256` | `decision_decisions` |
| Результат прогноза | `request_id` + статус запроса | `forecast_requests` |
| Результат индексации | `job_id` + `attempt` + статус версии | `regulation_versions` |
| Исходящие запросы в ТМС | `request_id`, `Idempotency-Key` (постоянны для операции) | `decision_operations` |
