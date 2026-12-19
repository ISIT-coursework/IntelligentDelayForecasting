# Модуль monitoring

**Назначение:** ситуации по посещениям, правила приоритета, перечень и карточка. Ситуация — сквозной
`correlation_id` (S-03). **Контракт:** `idf/monitoring/v1`. **Требования:** FR-05, U-02, U-04, U-09, U-10, P-01, P-02, R-07.

## Модель

### Агрегат `Situation`

| Поле | Правило |
| --- | --- |
| id | UUIDv7 |
| trip_id, visit_id, desk_id, recipient_id | Копия из trip на момент открытия (desk/recipient обновляются при пересчёте) |
| status | `OPEN → DECIDED → CLOSED`; `OPEN → CLOSED` |
| priority_score, priority_level, reasons[] | Результат последнего пересчёта |
| last_prediction (id, probability, model_version) | Для строки списка |
| planned_arrival_utc | Для сортировки |
| open_operation_ids[] | Нетерминальные операции ТМС по ситуации |
| opened_at, updated_at, closed_at, close_reason, version | |

**Инвариант:** не более одной ситуации со статусом ≠ CLOSED на посещение
(`UNIQUE (visit_id) WHERE status <> 'closed'`).

### Факты для правил (`SituationInputs`)

Собираются при пересчёте из фасадов trip и forecast и из собственного состояния:

```go
type SituationInputs struct {
    VisitStatus         string    // pending/arrived/...
    TripStatus          string
    PlannedArrival      time.Time
    SlotConfirmed       bool
    Freshness           Freshness // last_received_at, stale
    Forecast            ForecastState // availability, above_threshold, probability, model_version
    PlanChangedAt       *time.Time    // время последнего TripPlanAccepted, затронувшего посещение
    OpenOperationStates []string      // по ситуации
    LastOperationRejectedAt *time.Time
    HasDecisions        bool
}
```

### Правила приоритета (чистая функция `Evaluate(inputs, rulesConfig, now) []PriorityReason`)

| Код | Условие | Вес (конфиг) | Текст причины |
| --- | --- | --- | --- |
| `high_delay_risk` | `Forecast.availability = AVAILABLE ∧ above_threshold` | 50 | «Вероятность задержки {p:.0%} не ниже порога {t:.0%} (модель {v})» |
| `prediction_unavailable` | `Forecast.availability = UNAVAILABLE` | 20 | «Прогноз недоступен: {reason}» |
| `stale_data` | `Freshness.stale` | 15 | «Нет обновлений с {last_received_at}» |
| `operation_unknown_outcome` | Есть операция в `UNKNOWN` | 60 | «Исход запроса в ТМС неизвестен — требуется сверка» |
| `operation_rejected` | Последняя операция `REJECTED` позже последнего решения | 40 | «ТМС отказала в запросе» |
| `plan_changed` | `now − PlanChangedAt ≤ within` | 10 | «План изменён {t}» |
| `reception_window_soon` | `0 ≤ PlannedArrival − now ≤ within` и посещение PENDING | 25 | «Плановое прибытие через {d}» |
| `slot_not_confirmed` | Есть операция переноса в `ACCEPTED/PENDING` | 10 | «Перенос запрошен, слот не подтверждён» |

`score = Σ weight`; `level`: ≥ critical → CRITICAL, ≥ high → HIGH, ≥ medium → MEDIUM, иначе LOW.
Правила — только подсказки: ни одно правило не утверждает нарушение регламента (ТЗ FR-05).

## Жизненный цикл

| Событие | Действие |
| --- | --- |
| Пересчёт посещения без незакрытой ситуации, `score ≥ open_threshold`, посещение PENDING/ARRIVED | Открыть `OPEN`; outbox `SituationOpened` |
| Пересчёт открытой ситуации | Обновить score/reasons; при смене level — outbox `SituationPriorityChanged` |
| `DecisionRecorded` kind = NO_ACTION | `→ CLOSED` (`decision_without_operation`) |
| `DecisionRecorded` с операцией | `OPEN → DECIDED`; добавить operation_id в `open_operation_ids` |
| `TmsOperationStateChanged` в терминальное, нет других открытых операций | `CONFIRMED → CLOSED(operation_completed)`; `REJECTED/FAILED → OPEN` (причина `operation_rejected`) |
| `TmsOperationStateChanged` → `UNKNOWN` | статус не меняется, пересчёт (причина `operation_unknown_outcome`) |
| Посещение COMPLETED/SKIPPED/CANCELLED или рейс CANCELLED | `→ CLOSED` (`visit_completed`/`visit_cancelled`/`trip_cancelled`); если есть нетерминальные операции — остаётся DECIDED до их завершения |
| `OPEN`, решений нет, `score < close_threshold` | `→ CLOSED(risk_resolved)` |

Повторное открытие — новая ситуация (новый id). История изменений score/status — `monitoring_situation_history`.

## Use cases

### Rescore(visitID) — внутренний

Вызывается обработчиками событий и фоновой задачей. В транзакции: загрузить ситуацию `FOR UPDATE`
(или отсутствие), собрать `SituationInputs` (чтение фасадов — ДО транзакции, чтобы не держать блокировку
во время чтения; затем повторная проверка версии ситуации), применить правила и жизненный цикл, outbox.

### Consumers

| Группа | События | Действие |
| --- | --- | --- |
| `core.monitoring.trip-events` | `TripPlanAccepted` | Rescore всех added/changed/removed посещений; запомнить `plan_changed_at` |
| | `VisitFactRecorded` | Rescore посещения |
| | `TripSnapshotCreated` | — (игнор) |
| `core.monitoring.forecast-events` | `VisitPredictionAccepted`, `VisitPredictionUnavailable` | Rescore посещения |
| `core.monitoring.decision-events` | `DecisionRecorded`, `TmsOperationStateChanged` | Применить жизненный цикл, Rescore |

### Фоновая `situation_rescorer` (`monitoring.rescore_interval`)

Rescore для: открытых ситуаций (время влияет на `stale_data`, `reception_window_soon`) и посещений рейсов из
`trip/facade.ListStaleActiveTrips` (чтобы ситуация открылась по `stale_data` без событий). Пакеты по 200.

### ListSituations (RPC)

Диспетчер: принудительный фильтр по участкам. Фильтры: статусы (по умолчанию OPEN, DECIDED), recipient,
desk, min_priority, trip. Сортировка `priority_score DESC, planned_arrival_utc ASC, id`. Индекс под сортировку
обязателен (P-01 ≤ 2 с). `freshness` в строке вычисляется по `trip.last_received_at` (денормализован
в ситуации при пересчёте + пересчитывается `stale` на чтении по текущему времени).

### GetSituationCard (RPC)

Доступ по `desk_id` ситуации → иначе `situation_not_found`. Параллельно (errgroup, общий дедлайн 1,5 с):
trip (рейс, посещение, последняя позиция), forecast (VisitForecast, TripAssessment), advisory (последняя
рекомендация по ситуации), decision (решения и операции по ситуации) — через фасады
(`advisory/facade.GetLatestBySituation`, `decision/facade.ListBySituation` добавляются в фасады этих модулей).
Сбой необязательной части (advisory/decision/forecast) не ломает карточку: поле пустое, причина в логе;
сбой trip → ошибка.

## Тесты (обязательные)

Каждое правило по отдельности; суммирование и уровни; открытие/закрытие с гистерезисом; одна незакрытая
ситуация на посещение (конкурентный Rescore); жизненный цикл по событиям решений и операций; диспетчер не видит
чужой участок (404); карточка собирается при недоступном forecast.
