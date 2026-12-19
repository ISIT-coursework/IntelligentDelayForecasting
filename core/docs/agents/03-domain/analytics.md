# Модуль analytics

**Назначение:** отчёты и выборки для аналитика из ClickHouse (FR-14, P-10). Только чтение; доменной модели нет
(`domain/` отсутствует). **Контракт:** `idf/analytics/v1`.

## Источник данных

PeerDB реплицирует таблицы PostgreSQL в ClickHouse (см. [clickhouse-peerdb.md](../04-infrastructure/clickhouse-peerdb.md)).
Модуль читает **только** представления `idf_analytics.*` (views поверх реплицированных таблиц), а не сырые
таблицы реплики — это изолирует запросы от изменений схемы PostgreSQL.

## Актуальность (`ReplicaFreshness`)

`data_as_of` = `min` по реплицируемым таблицам отчёта значения `max(_peerdb_synced_at)`; `lag_seconds = now − data_as_of`.
Возвращается в каждом ответе; UI показывает «данные на {data_as_of}» (FR-14).

## Определения метрик (НОРМАТИВНО)

| Метрика | Определение |
| --- | --- |
| Период | По дате `planned_arrival_utc` посещения (UTC), границы включительно |
| `visits` | Посещения текущих версий планов с planned_arrival в периоде |
| `visits_with_arrival_fact` | С фактом ARRIVED (или DEPARTED без ARRIVED — тогда время DEPARTED) |
| `delayed_visits` | `actual_arrival > planned_arrival` (событие `visit_arrival_after_planned_eta`) |
| `predictions` | Принятые прогнозы (`status ∈ {current, superseded}`) по посещениям периода |
| `predictions_above_threshold` | Из них `above_threshold` |
| Пара для качества | Последний принятый прогноз с `snapshot_as_of < actual_arrival` + факт |
| `brier_score` | mean((p − y)²) по парам |
| Матрица ошибок | порог из запроса или `forecast.risk_threshold`, `p ≥ t` = положительный |
| Калибровка | 10 равных интервалов [0;0,1), …, [0,9;1] |

## Use cases

`GetDelayOverview`, `GetPredictionQuality`, `ListVisitRecords`:
1. Проверка периода: `from ≤ to` (`period_invalid`), длина ≤ `analytics.max_period_days` (`period_too_long`).
2. Параметризованный SQL к ClickHouse с `max_execution_time = clickhouse.query_timeout`.
3. Ошибка соединения → `dependency_unavailable{dependency: clickhouse}`.
4. `ListVisitRecords` — keyset-пагинация по `(planned_arrival, visit_id)`.

Все три отчёта поддерживают фильтры `recipient_id` и `desk_id` по получателю посещения и участку рейса.
Аналитик видит все участки. Диспетчеру RPC недоступны (403 по роли).

## Тесты (обязательные)

SQL-запросы — интеграционные тесты на testcontainers ClickHouse с фикстурой view; проверка формул на малом
наборе с известным ответом; проверка `data_as_of`.
