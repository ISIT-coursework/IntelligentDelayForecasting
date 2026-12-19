# Карта модулей

## Модули (bounded contexts)

| Модуль | Тип | Ответственность | Требования | Спецификация |
| --- | --- | --- | --- | --- |
| `identity` | supporting | Пользователи, участки, сеансы, API-ключи, принципал | FR-15, IM-04 | [identity.md](../03-domain/identity.md) |
| `trip` | core | Приём планов/фактов/телеметрии, версии плана, посещения, получатели, снимки, актуальность | FR-01, FR-02, R-04, R-07, P-08, IF-02/03/06 | [trip.md](../03-domain/trip.md) |
| `forecast` | core | Запросы прогноза, мост к ML, приём результата, общая оценка рейса | FR-03, FR-04, R-05, IM-08, S-04 | [forecast.md](../03-domain/forecast.md) |
| `monitoring` | core | Ситуации, правила приоритета, перечень и карточка | FR-05, U-02, U-04, U-10, S-03 | [monitoring.md](../03-domain/monitoring.md) |
| `regulation` | core | Документы и версии регламентов, файлы, индексация, публикация, проблемы | FR-06, R-10, IF-08, P-09 | [regulation.md](../03-domain/regulation.md) |
| `advisory` | core | Рекомендации и вопросы к регламентам через RAG, проверка ссылок | FR-07, FR-08, R-06, IM-06, IM-07, P-04 | [advisory.md](../03-domain/advisory.md) |
| `decision` | core | Решения диспетчера, операции ТМС, отправка, сверка, трассировка | FR-09–FR-13, R-02, R-03, R-08, IF-04/05/07 | [decision.md](../03-domain/decision.md) |
| `analytics` | supporting | Отчёты из ClickHouse-реплики | FR-14, P-10 | [analytics.md](../03-domain/analytics.md) |
| `audit` | generic | Журнал аудита | FR-13 | [audit-notification.md](../03-domain/audit-notification.md) |
| `notification` | generic | Уведомления в мессенджер (опционально) | — | [audit-notification.md](../03-domain/audit-notification.md) |

## Граф зависимостей

Стрелка `A → B` = A читает B через `B/facade` (синхронно). Пунктир — реакция на события B.

```mermaid
flowchart LR
  identity[identity]
  trip[trip]
  forecast[forecast]
  monitoring[monitoring]
  regulation[regulation]
  advisory[advisory]
  decision[decision]
  analytics[analytics]
  audit[audit]
  notification[notification]

  forecast --> trip
  monitoring --> trip
  monitoring --> forecast
  monitoring -. карточка, только чтение .-> advisory
  monitoring -. карточка, только чтение .-> decision
  advisory --> monitoring
  advisory --> trip
  advisory --> forecast
  advisory --> regulation
  decision --> monitoring
  decision --> trip
  decision --> advisory
  decision --> forecast
  decision --> audit

  trip -. TripSnapshotCreated .-> forecast
  trip -. TripPlanAccepted / VisitFactRecorded .-> monitoring
  forecast -. VisitPredictionAccepted / Unavailable .-> monitoring
  decision -. DecisionRecorded / TmsOperationStateChanged .-> monitoring
  decision -. TmsOperationStateChanged CONFIRMED .-> trip
  monitoring -. Situation* .-> notification
  decision -. TmsOperationStateChanged .-> notification
```

Единственный цикл чтения — `monitoring ↔ advisory/decision`: monitoring читает их фасады только для
сборки карточки (`GetSituationCard`), а они читают `monitoring/facade.GetSituation`. Go-цикла импортов нет,
т. к. пакеты `facade` не импортируют друг друга и модули. Других циклов быть не должно. `identity` используется всеми **только** через
`authctx.Principal` в контексте (не через фасад). `audit` — порт `AuditWriter`, вызываемый внутри
транзакции модуля-источника.

### Исключения

| Исключение | Почему | Как |
| --- | --- | --- |
| `advisory` создаёт проблему регламентов | Конфликт обнаружен при ответе RAG, проблема должна появиться атомарно с рекомендацией | Через событие запрещено (лишняя задержка не критична, но нарушает атомарность). Используется **команда фасада** `regulation/facade.ReportIssue(ctx, …)`, вызываемая в той же транзакции (`tx` передаётся через ctx) |
| `audit` пишется синхронно | Аудит должен быть атомарен с изменением | Порт `AuditWriter`, реализация пишет в `audit_entries` той же транзакцией |
| `forecast.RefreshTripForecast` создаёт снимок | Ручной запрос прогноза — команда диспетчера; снимок принадлежит `trip` | Команда фасада `trip/facade.CreateSnapshot(ctx, tripID, reason=MANUAL)` в отдельной транзакции `trip`; дальнейшее — обычным событием `TripSnapshotCreated` |
| `trip` обновляет слот по подтверждению операции | IF-07: слот — из подтверждения ТМС | Через событие `TmsOperationStateChanged(to=CONFIRMED, kind=RECEPTION_RESCHEDULE)` — не исключение, приведено для ясности |

## Владение данными

| Модуль | Таблицы PostgreSQL | Публикует (топик) | Потребляет |
| --- | --- | --- | --- |
| identity | `identity_users`, `identity_desks`, `identity_user_desks`, `identity_sessions`, `identity_integration_clients` | — | — |
| trip | `trip_trips`, `trip_recipients`, `trip_plan_versions`, `trip_visits`, `trip_visit_plans`, `trip_visit_facts`, `trip_positions`, `trip_snapshots`, `trip_inbound_events` | `idf.trip.events.v1` | `idf.decision.events.v1` (слот) |
| forecast | `forecast_requests`, `forecast_predictions`, `forecast_visit_state` | `idf.forecast.prediction-requests.v1`, `idf.forecast.events.v1` | `idf.trip.events.v1`, `idf.forecast.prediction-results.v1`, (`prediction-requests` в режиме моста) |
| monitoring | `monitoring_situations`, `monitoring_situation_history` | `idf.monitoring.events.v1` | `idf.trip.events.v1`, `idf.forecast.events.v1`, `idf.decision.events.v1` |
| regulation | `regulation_documents`, `regulation_versions`, `regulation_index_jobs`, `regulation_issues` | `idf.regulation.index-requests.v1`, `idf.regulation.events.v1` | `idf.regulation.index-results.v1` |
| advisory | `advisory_recommendations`, `advisory_citations`, `advisory_queries` | — | — |
| decision | `decision_decisions`, `decision_operations`, `decision_operation_transitions`, `decision_inbound_updates` | `idf.decision.events.v1` | — (обратные статусы ТМС приходят через gRPC) |
| analytics | — (ClickHouse, только чтение) | — | — |
| audit | `audit_entries` | — | — |
| notification | `notification_deliveries` | — | `idf.monitoring.events.v1`, `idf.decision.events.v1` |
| platform | `outbox_messages`, `inbox_messages` | — | — |

## Фасады (публичные синхронные API модулей)

Сигнатуры — нормативные. DTO фасада — простые структуры в пакете `facade` (без доменных типов).

```go
// trip/facade
type Trips interface {
    GetTripContext(ctx context.Context, tripID xid.ID) (TripContext, error)            // trip_not_found
    GetVisitContext(ctx context.Context, visitID xid.ID) (VisitContext, error)         // visit_not_found
    GetSnapshot(ctx context.Context, snapshotID xid.ID) (Snapshot, error)
    GetPlanVersion(ctx context.Context, tripID xid.ID, version int64) (PlanVersion, error)
    GetFreshness(ctx context.Context, tripID xid.ID) (Freshness, error)
    ListStaleActiveTrips(ctx context.Context, olderThan time.Time, limit int) ([]xid.ID, error)
    GetRecipient(ctx context.Context, recipientID xid.ID) (Recipient, error)
    // Команда (исключение, см. выше). Учитывает trip.snapshot.manual_cooldown:
    // при повторе в пределах cooldown возвращает существующий снимок, created=false.
    CreateSnapshot(ctx context.Context, tripID xid.ID, reason SnapshotReason) (snapshotID xid.ID, created bool, err error)
}

// forecast/facade
type Forecasts interface {
    GetVisitForecast(ctx context.Context, visitID xid.ID) (VisitForecast, error)        // всегда возвращает состояние, не ошибку "нет прогноза"
    GetTripAssessment(ctx context.Context, tripID xid.ID) (TripAssessment, error)
    GetPrediction(ctx context.Context, predictionID xid.ID) (Prediction, error)
    // Прогноз, бывший CURRENT для посещения в момент at (accepted_at <= at, максимальный snapshot_as_of);
    // prediction_not_found, если такого не было. Нужен трассировке решения без рекомендации.
    GetCurrentPredictionAt(ctx context.Context, visitID xid.ID, at time.Time) (Prediction, error)
}

// monitoring/facade
type Situations interface {
    GetSituation(ctx context.Context, situationID xid.ID) (Situation, error)            // situation_not_found
}

// regulation/facade
type Regulations interface {
    ListAllowedVersions(ctx context.Context, recipientID xid.ID, asOf civil.Date) ([]AllowedVersion, error)
    GetVersionRef(ctx context.Context, versionID xid.ID) (VersionRef, error)
    ReportIssue(ctx context.Context, cmd ReportIssueCommand) (issueID xid.ID, err error) // в транзакции вызывающего
}

// advisory/facade
type Recommendations interface {
    GetRecommendation(ctx context.Context, recommendationID xid.ID) (Recommendation, error)
    GetLatestBySituation(ctx context.Context, situationID xid.ID) (*Recommendation, error) // nil, если нет
}

// decision/facade
type Decisions interface {
    ListBySituation(ctx context.Context, situationID xid.ID, limit int) ([]Decision, []Operation, error)
}

// audit/facade
type Audit interface {
    Write(ctx context.Context, entry Entry) error                                      // в транзакции вызывающего
    ListByObjects(ctx context.Context, refs []ObjectRef) ([]Entry, error)
}
```

**Фасады не проверяют область доступа** — это делает вызывающий use case по данным, которые фасад вернул
(например `TripContext.DeskID`).
