# Внешние интеграции

| Система | Направление | Протокол | Контракт | Модуль / адаптер |
| --- | --- | --- | --- | --- |
| ТМС (симулятор на стенде) | ТМС → core | HTTP/JSON через гейтвей | `idf/integration/v1` (TmsIntegrationService) | trip `transport/grpc`, decision `transport/grpc` |
| ТМС | core → ТМС | HTTP/JSON | [`contracts/external/tms-outbound.openapi.yaml`](../../../contracts/external/tms-outbound.openapi.yaml) | decision `adapters/tms` |
| Мониторинг транспорта | → core | HTTP/JSON через гейтвей | `idf/integration/v1` (TelematicsIntegrationService) | trip |
| Сервис прогноза (ML) | core ↔ ML | HTTP `POST /v1/predict` (мост) или Kafka | `ml-rag/TruckDelayPrediction/openapi.json`, `idf/events/v1/forecast_events.proto` | forecast `adapters/mlhttp`, `transport/kafka` |
| RAG | core → RAG | HTTP `POST /v1/answer`, `/v1/search` | `ml-rag/RegulationsRAG/openapi.json` | advisory `adapters/rag` |
| Индексация | core ↔ indexing | Kafka | `idf/events/v1/regulation_events.proto` | regulation |
| Хранилище файлов | core → S3 | S3 API | [object-storage.md](../04-infrastructure/object-storage.md) | regulation `adapters/s3` |
| ClickHouse | core → CH | native | [clickhouse-peerdb.md](../04-infrastructure/clickhouse-peerdb.md) | analytics `adapters/clickhouse` |
| Мессенджер | core → bot API | HTTPS | Telegram Bot API `sendMessage` | notification `adapters/telegram` |

Общие правила HTTP-клиентов (`platform/httpclient`): тайм-аут на запрос из конфигурации, `User-Agent: idf-core/<version>`,
заголовок `X-Request-ID` = текущий request/correlation id, метрики
`idf_http_client_requests_total{target,code}` и `…_duration_seconds{target}`, логирование без тел и без `Authorization`.
Ретраи — только там, где это явно разрешено ниже.

## ТМС: входящие сообщения

- Аутентификация: API-ключ `ROLE_TMS_INTEGRATION`.
- Пакет валидируется целиком по PGV (структура) → 400 при нарушении (IF-06). Далее каждый элемент
  обрабатывается **независимо** в своей транзакции; результат — `ItemOutcome`.
- Идемпотентность по `(source, event_id)` в `trip_inbound_events` / `decision_inbound_updates` (R-04):
  повтор → `DUPLICATE` с тем же `object_id`.
- Время обязано иметь смещение (IM-05) → иначе элемент `INVALID` / `invalid_time_format`.
- Классы ошибок элемента (IF-10): `invalid_input` (структура/значения), `operation_refused`
  (бизнес-отказ: устаревшая ревизия → это `STALE`, не ошибка), `temporarily_unavailable` (БД недоступна —
  тогда весь RPC возвращает 503 и отправитель повторяет пакет целиком; повтор безопасен).

Детальная обработка — [trip.md](../03-domain/trip.md#приём-плана-ingesttripplans) и
[decision.md](../03-domain/decision.md#приём-обратных-статусов-applyoperationupdates).

## ТМС: исходящие операции (decision `adapters/tms`)

Порт:

```go
type TmsGateway interface {
    SubmitPlanChange(ctx context.Context, req PlanChangeSubmission) (SubmitResult, error)
    SubmitReschedule(ctx context.Context, req RescheduleSubmission) (SubmitResult, error)
    LookupByRequest(ctx context.Context, requestID xid.ID) (LookupResult, error)
}

type SubmitResult struct {
    Outcome             SubmitOutcome // Accepted | InProgress | Confirmed | Rejected | NotDelivered | Unknown
    ExternalOperationID string
    Slot                *Slot         // для Confirmed переноса
    ReasonCode, Message string
}
type LookupResult struct {
    Found  bool              // false только при HTTP 404
    Status SubmitResult
}
```

Маппинг ответа отправки (НОРМАТИВНО):

| Ответ ТМС | `SubmitOutcome` | Новое состояние операции |
| --- | --- | --- |
| 200 `confirmed` (+slot для переноса) | `Confirmed` | `CONFIRMED` |
| 200 `rejected` | `Rejected` | `REJECTED` |
| 200/202 `accepted` | `Accepted` | `ACCEPTED` |
| 200/202 `in_progress` | `InProgress` | `PENDING` |
| 400 / 422 (`invalid_input`) | `Rejected` (reason = code ТМС) | `REJECTED` |
| 409 (`operation_refused`) | `Rejected` | `REJECTED` |
| 503 (`temporarily_unavailable`) — ответ получен | `NotDelivered` | `PREPARED` (повтор по расписанию) |
| Ошибка соединения ДО отправки запроса (dial/DNS/TLS refused) | `NotDelivered` | `PREPARED` |
| Тайм-аут, обрыв, 5xx кроме 503, неразбираемый ответ, `confirmed` без slot для переноса | `Unknown` | `UNKNOWN` |

- Признак «до отправки» определяется по типу ошибки `net.OpError` с `Op == "dial"`; всё прочее — `Unknown`.
- 2xx сам по себе НЕ означает исполнения: решает поле `status` (ТЗ 3.2.4.2).
- Заголовки: `Authorization: Bearer <decision.tms.api_key>`, `Idempotency-Key: <external_idempotency_key>`,
  `X-Request-ID: <request_id>`.

Маппинг сверки `LookupByRequest`: 404 → `Found=false` (запрос не доходил → `PREPARED`, можно отправлять);
200 → как таблица выше; тайм-аут/5xx/503 → ошибка `KindUnavailable` (операция остаётся в текущем состоянии,
следующая попытка по `reconcile_backoff`).

## Сервис прогноза — мост `http_bridge`

Consumer `core.forecast.bridge` топика `prediction-requests`:

1. Если `expires_at < now` → опубликовать `VisitPredictionProduced{outcome: FAILED, error_code: "request_expired"}`.
2. `POST {forecast.bridge.base_url}/v1/predict` с телом = `features` (поля 1:1, см. `VisitFeatures`).
   Тайм-аут `forecast.bridge.timeout` (2 с; P-03 — 1 с на модель).
3. Ответ 200 → `SUCCEEDED`, `delay_probability`, `model_version` из тела; `model_sha256` — из
   `GET /health` (кэш 5 мин); `event_code` = `forecast.event_code`.
   422 → `INVALID_INPUT` (`error_code: "model_rejected_input"`); 5xx/тайм-аут → повтор до
   `max_attempts` в пределах `expires_at`, затем `FAILED` (`prediction_service_unavailable`).
4. Опубликовать результат в `prediction-results` (напрямую продюсером, outbox не нужен: приём идемпотентен по `request_id`).
5. Закоммитить офсет.

Мост не пишет в БД. Параллелизм — `forecast.bridge.concurrency` воркеров (ключ = visit_id, порядок в ключе не важен).

## RAG (advisory `adapters/rag`)

Порт:

```go
type RagClient interface {
    Answer(ctx context.Context, q RagQuery) (RagAnswer, error) // POST /v1/answer
    Search(ctx context.Context, q RagQuery) (RagSearch, error) // POST /v1/search
}
type RagQuery struct {
    Query          string
    RecipientCode  string     // filters.recipient_id и shipment_context.recipient_id
    AsOf           civil.Date // filters.as_of
    PlannedETA     *time.Time // shipment_context.planned_eta (локальное время точки, без смещения — как в корпусе)
    ShipmentDate   *civil.Date
    DelayProb      *float64   // shipment_context.delay_probability
    ExpectedArrival *time.Time // только подтверждённое значение
    TopK           int
}
```

Тело запроса (`Request` RAG OpenAPI):

```json
{
  "query": "…",
  "filters": {"recipient_id": "CMHEXPUNMB", "as_of": "2026-08-22"},
  "shipment_context": {"recipient_id": "CMHEXPUNMB", "planned_eta": "2026-08-22T20:02:42",
                       "shipment_date": "2026-08-22", "delay_probability": 0.62},
  "top_k": 5
}
```

НЕ передавать: `trip_id`, `visit_id`, данные водителя, координаты, внутренние UUID (ТЗ 3.2.4.4: только необходимый контекст).

Маппинг ответа:

| RAG | core |
| --- | --- |
| `status = answered` | `GROUNDED` (если после фильтрации осталась ≥ 1 ссылка, иначе `NO_SOURCES`) |
| `status = insufficient_context` | `INSUFFICIENT_CONTEXT` |
| `status = conflicting_sources` | `CONFLICTING_SOURCES` |
| HTTP 429/502/503, `APIError.status ∈ {generation_error, service_unavailable}`, тайм-аут | вызвать `Search` → `SEARCH_ONLY`; если и он неуспешен → `UNAVAILABLE` |
| `Source.metadata.document_id`, `Source.version` | `document_id` и `version_id` core (контракт индексации: indexing записывает в метаданные фрагментов UUID документа и UUID версии core) |

Ретраев нет (бюджет P-04). `Search` используется и для `SearchRegulations`.

**Разрыв G-1** ([open-questions.md](../05-delivery/open-questions.md)): RAG фильтрует по `recipient_id`
и `as_of`, но не по списку разрешённых версий. core ОБЯЗАН отбрасывать источники вне `AllowedVersions`.

## Сервис индексации

Контракт событий — `regulation_events.proto`. Требования к сервису indexing (для его команды):

- читать оригинал по `object_bucket/object_key`, сверять `sha256` (иначе `FAILED_PERMANENT/checksum_mismatch`);
- PDF без текстового слоя → `FAILED_PERMANENT/no_text_layer` (IF-08);
- метаданные каждого фрагмента: `document_id` (UUID core), `version` (= `version_id` UUID core), `recipient_id`
  (= `recipient_code`), `effective_from`, `effective_to`, `status` (`draft` до публикации, `published`
  после `RegulationVersionPublished`, `archived` после `RegulationVersionWithdrawn`);
- XML разбирается без разрешения внешних сущностей; лимиты времени и памяти на документ.

## Мессенджер

Только при `notification.enabled=true`. `POST https://api.telegram.org/bot<token>/sendMessage`
`{chat_id, text}`. Текст без персональных данных: номер рейса, получатель (код), уровень приоритета, причина,
ссылка на карточку. Ошибки доставки не влияют на бизнес-процесс; 3 попытки, затем `notification_deliveries.status = failed`.
