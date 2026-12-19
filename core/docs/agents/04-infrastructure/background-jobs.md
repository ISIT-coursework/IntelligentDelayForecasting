# Фоновые задачи и потребители

Все задачи запускаются `platform/runner` из `bootstrap/workers.go`, если имя есть в `workers.enabled`.
Каждая задача: завершается по `ctx.Done()`, логирует старт/стоп, публикует метрики
`idf_job_runs_total{job,result}`, `idf_job_duration_seconds{job}`. Задачи, которые не должны выполняться
параллельно в нескольких процессах, берут advisory lock PostgreSQL (`pg_try_advisory_lock(hashtext(job))`)
либо используют `FOR UPDATE SKIP LOCKED`.

## Периодические задачи

| Имя (`workers.enabled`) | Модуль | Период | Конкурентность | Действие |
| --- | --- | --- | --- | --- |
| `outbox_relay` | platform | 200 мс | advisory lock | Публикация outbox → Kafka |
| `tms_dispatcher` | decision | 1 с | `SKIP LOCKED` | `Dispatch` для `prepared` с `next_attempt_at ≤ now` (по 20) |
| `tms_reconciler` | decision | 5 с | `SKIP LOCKED` | `Reconcile` для `unknown/accepted/pending` с `next_attempt_at ≤ now` (по 20) |
| `snapshot_scheduler` | trip | 1 мин | advisory lock | Снимки `SCHEDULED` |
| `prediction_expiry` | forecast | 30 с | `SKIP LOCKED` | Истечение запросов прогноза |
| `situation_rescorer` | monitoring | `monitoring.rescore_interval` | advisory lock | Пересчёт открытых ситуаций и устаревших рейсов |
| `index_watchdog` | regulation | 1 мин | advisory lock | `INDEXING` дольше `index_timeout` → `INDEX_FAILED` |
| `object_gc` | regulation | 24 ч | advisory lock | Удаление объектов S3 без версии старше 24 ч |
| `session_cleanup` | identity | 1 ч | advisory lock | Удаление старых сеансов |
| `retention` | platform/trip | 24 ч | advisory lock | Очистка outbox (7 дн.), inbox (30 дн.), позиций (`positions_retention`) |

## Потребители Kafka (`consumers`)

| Consumer group | Топик | Обработчик | Модуль |
| --- | --- | --- | --- |
| `core.forecast.trip-events` | `idf.trip.events.v1` | `TripSnapshotCreated` → `OnSnapshotCreated` | forecast |
| `core.forecast.results` | `idf.forecast.prediction-results.v1` | `AcceptPredictionResult` | forecast |
| `core.forecast.bridge` (только `forecast_bridge` и `mode=http_bridge`) | `idf.forecast.prediction-requests.v1` | мост к ML | forecast |
| `core.monitoring.trip-events` | `idf.trip.events.v1` | `TripPlanAccepted`, `VisitFactRecorded` | monitoring |
| `core.monitoring.forecast-events` | `idf.forecast.events.v1` | `VisitPrediction*` | monitoring |
| `core.monitoring.decision-events` | `idf.decision.events.v1` | `DecisionRecorded`, `TmsOperationStateChanged` | monitoring |
| `core.trip.decision-events` | `idf.decision.events.v1` | `TmsOperationStateChanged` (слот) | trip |
| `core.regulation.index-results` | `idf.regulation.index-results.v1` | `OnIndexCompleted` | regulation |
| `core.notification.monitoring-events` (только `notification`) | `idf.monitoring.events.v1` | уведомления | notification |
| `core.notification.decision-events` (только `notification`) | `idf.decision.events.v1` | уведомления | notification |

Неизвестный `event_type` в топике, где обработчик для него не зарегистрирован, но тип известен схеме
(например `TripSnapshotCreated` для monitoring) — **пропускается** без DLQ. Неизвестный схеме тип → DLQ.

## Старт и восстановление

Перед запуском задач: `decision.RecoverInFlight` (SENDING → UNKNOWN). Потребители начинают с
закоммиченного офсета; новая группа — с `earliest` (дедупликация inbox защищает от повторов).

## Нагрузка на стенде (PH-01)

Суммарный пул соединений PostgreSQL — `postgres.max_conns = 20`. Параллелизм внутри задач ограничен:
dispatcher/reconciler — 4 одновременных сетевых вызова; мост прогноза — `forecast.bridge.concurrency` (4).
