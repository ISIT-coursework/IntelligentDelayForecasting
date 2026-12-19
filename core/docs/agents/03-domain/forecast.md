# Модуль forecast

**Назначение:** запросы прогноза по посещениям, приём результатов с проверками, состояние прогноза посещения,
общая оценка рейса. **Контракты:** `idf/forecast/v1`, `idf/events/v1/forecast_events.proto`.
**Требования:** FR-03, FR-04, R-05, IM-08, S-04, P-03.

Ключевое правило: **вероятность — подсказка, а не ETA.** Модуль не вычисляет время прибытия, минуты
опоздания или нарушение окна.

## Модель

### `PredictionRequest` (агрегат)

| Поле | Правило |
| --- | --- |
| id = request_id | UUIDv7 |
| trip_id, visit_id, snapshot_id, plan_version, snapshot_as_of | Из снимка |
| feature_set_version | `forecast.feature_set_version` |
| features (jsonb) | `VisitFeatures`, построенные из снимка |
| status | `REQUESTED → {COMPLETED, FAILED, EXPIRED, SUPERSEDED}` |
| requested_at, expires_at (= requested_at + `request_ttl`) | |
| result_prediction_id | Для COMPLETED |
| failure_code | Для FAILED/EXPIRED |

Переходы: `REQUESTED → COMPLETED` (результат принят или отклонён как stale/invalid — запрос закрыт),
`REQUESTED → FAILED` (outcome FAILED/INVALID_INPUT), `REQUESTED → EXPIRED` (истёк `expires_at`),
`REQUESTED → SUPERSEDED` (создан запрос по более новому снимку для того же посещения).
Терминальные статусы не меняются; повторный результат для закрытого запроса игнорируется (лог `Info`).

### `Prediction` (неизменяема, кроме статуса CURRENT → SUPERSEDED)

Поля — см. proto `Prediction`. Плюс `snapshot_as_of` для сравнения свежести.

### `VisitForecastState` (проекция на посещение, `forecast_visit_state`)

`visit_id (PK), trip_id, availability, reason_code, current_prediction_id, last_request_id, updated_at`.
Единственный источник для `VisitForecast.availability`.

| availability | Когда устанавливается |
| --- | --- |
| PENDING | Создан запрос, и нет CURRENT по снимку не старее него |
| AVAILABLE | Принят CURRENT |
| UNAVAILABLE | Запрос FAILED/EXPIRED (reason: `prediction_service_unavailable`, `prediction_request_expired`, `prediction_input_invalid`, `prediction_rejected_invalid`) |
| NOT_APPLICABLE | Посещение терминально, нет телеметрии, `gps_time ≥ planned_eta`, рейс отменён (reason: `visit_completed`, `visit_cancelled`, `no_telemetry`, `planned_time_passed`, `trip_cancelled`) |

При UNAVAILABLE предыдущий CURRENT (если есть) остаётся в `current_prediction_id` и отдаётся клиенту
вместе с availability = UNAVAILABLE (клиент показывает «устаревший прогноз» — U-09).

## Построение признаков (`feature_set_version = visit-features/v1`)

Из снимка и текущей версии плана для посещения V:

| Признак | Источник |
| --- | --- |
| trip_id | `trip.external_trip_id` |
| visit_id | `visit.external_visit_id` |
| recipient_id | `recipient.code` |
| customer_name, supplier_name, gps_provider | заголовок плана |
| origin_location | `origin.name` |
| destination_location | `visit.location.name` |
| distance_km | `trip.distance_km` |
| trip_start | `trip_start.source_value` (исходная строка со смещением) |
| planned_eta | `planned_arrival.source_value` |
| gps_time | `snapshot.position.observed_at` в RFC 3339 со смещением зоны точки (если неизвестна — UTC `Z`) |
| current_lat, current_lon | `snapshot.position` |
| destination_lat, destination_lon | `visit.location.point` |

Применимость (иначе NOT_APPLICABLE без запроса): статус посещения PENDING; есть position;
`trip_start ≤ gps_time < planned_eta` (ограничение модели, ml-rag API.md); рейс не CANCELLED/COMPLETED;
координаты точки заданы.

Функция построения признаков — чистая, покрыта тестом на эталонных строках датасета (FR-03: совпадение
классов и вероятностей ≤ 1e-6 при одинаковом входе).

## Use cases

### OnSnapshotCreated (consumer `core.forecast.trip-events`, `TripSnapshotCreated`)

1. Inbox-дедупликация.
2. Загрузить снимок через фасад trip (`GetSnapshot`) и контекст посещений.
3. Для каждого `pending_visit_id`: проверить применимость →
   - неприменимо: `VisitForecastState = NOT_APPLICABLE(reason)`, outbox `VisitPredictionUnavailable` НЕ публикуется;
   - применимо: закрыть открытые `REQUESTED` запросы этого посещения со снимком старее → `SUPERSEDED`;
     создать `PredictionRequest`; `VisitForecastState = PENDING`; outbox `VisitPredictionRequested`
     (топик `prediction-requests`, ключ visit_id, correlation_id = открытая situation_id не известна —
     используется `snapshot_id`).
4. Всё в одной транзакции.

`TripPlanAccepted` и `VisitFactRecorded` модулю forecast не нужны: снимок по этим событиям уже создаёт trip.

### AcceptPredictionResult (consumer `core.forecast.results`, `VisitPredictionProduced`)

В транзакции:

1. Inbox-дедупликация.
2. Найти запрос по `request_id` `FOR UPDATE`. Нет → лог `Warn`, метрика `idf_forecast_results_unmatched_total`, выход.
3. Проверить соответствие `snapshot_id/trip_id/visit_id` запросу; расхождение → сохранить Prediction со статусом
   `REJECTED_INVALID` (reason `identity_mismatch`), запрос → COMPLETED, состояние → UNAVAILABLE(`prediction_rejected_invalid`).
4. Запрос не REQUESTED (закрыт ранее) → выход (идемпотентность по request_id).
5. outcome ≠ SUCCEEDED → запрос FAILED(`error_code`), состояние → UNAVAILABLE(reason), outbox `VisitPredictionUnavailable`.
6. Проверки IM-08 и версии модели: `delay_probability` конечна и в [0;1]; `model_version ∈ accepted_model_versions`.
   Нарушение → Prediction `REJECTED_INVALID` (сохраняется для аудита), запрос COMPLETED,
   состояние UNAVAILABLE(`prediction_rejected_invalid`), outbox `VisitPredictionUnavailable`.
7. Сравнение свежести (ТЗ: поздний результат не заменяет актуальный): текущий CURRENT посещения с
   `snapshot_as_of > request.snapshot_as_of` → новый Prediction `REJECTED_STALE`, запрос COMPLETED,
   состояние не меняется. Иначе: прежний CURRENT → SUPERSEDED, новый → CURRENT
   (`above_threshold = p ≥ risk_threshold`), состояние AVAILABLE, outbox `VisitPredictionAccepted`.
8. Аудит не пишется (объём); прогноз сам является записью истории.

### ExpireRequests (фоновая `prediction_expiry`, каждые 30 с)

`REQUESTED` с `expires_at < now` → EXPIRED, состояние UNAVAILABLE(`prediction_request_expired`) если нет более
нового запроса, outbox `VisitPredictionUnavailable`. Пакетами по 200, `FOR UPDATE SKIP LOCKED`.

### RefreshTripForecast (RPC)

Доступ: рейс в участках диспетчера. Рейс COMPLETED/CANCELLED → `forecast_not_applicable`.
Вызвать `trip/facade.CreateSnapshot(tripID, MANUAL)` → вернуть `snapshot_id`, `requested_visits` = число
применимых посещений (оценка по текущему плану; фактические запросы создаст обработчик события).

### GetTripForecast / ListVisitPredictions (RPC)

Доступ через рейс. `GetTripForecast`: по каждому посещению текущего плана — `VisitForecast` из
`forecast_visit_state` + Prediction; посещения без записи состояния → NOT_APPLICABLE(`no_snapshot_yet`)
если у рейса нет снимков, иначе PENDING. Плюс `TripAssessment`.

## Общая оценка рейса (FR-04)

| `forecast.trip_assessment.method` | Результат |
| --- | --- |
| `none` (по умолчанию) | `status = METHOD_NOT_DEFINED`, `method = "none"`, value не заполняется |
| `max_visit_probability` | Если CURRENT есть у всех ожидаемых (PENDING-статус посещения) посещений → `AVAILABLE`, value = max p, event = `max_visit_delay_probability` («наибольшая вероятность задержки среди оставшихся посещений»); иначе `INSUFFICIENT_DATA` с `covered_visits/pending_visits` |

Сумма или произведение вероятностей ЗАПРЕЩЕНЫ (ТЗ FR-04).

## Мост `http_bridge`

См. [external-integrations.md](../02-contracts/external-integrations.md#сервис-прогноза--мост-http_bridge).
Работает только при `forecast.mode=http_bridge` и воркере `forecast_bridge`.

## Тесты (обязательные)

Поздний результат старого снимка → REJECTED_STALE и CURRENT не меняется; p = 1.2 / NaN → REJECTED_INVALID;
неизвестная версия модели → REJECTED_INVALID; повтор события результата → без изменений; истечение запроса →
UNAVAILABLE с сохранением прежнего прогноза; применимость (gps_time ≥ planned_eta → NOT_APPLICABLE);
метод `none` → METHOD_NOT_DEFINED; эталонные признаки совпадают с ml-rag `examples/predict.json`.
