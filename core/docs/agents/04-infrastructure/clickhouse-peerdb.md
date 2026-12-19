# ClickHouse и PeerDB

## Поток

```
PostgreSQL (publication idf_analytics, logical replication)
      │  PeerDB mirror "idf_analytics_cdc" (CDC, интервал синхронизации 10 с)
      ▼
ClickHouse database idf_raw   — таблицы-реплики (ReplacingMergeTree, создаёт PeerDB)
      │  представления
      ▼
ClickHouse database idf_analytics — views, которые читает модуль analytics
```

PeerDB не создаёт историю, которой нет в PostgreSQL (C4): аналитика по снимкам признаков — только через
`forecast_predictions` (содержит `snapshot_as_of`, `model_version`, `feature_set_version`).

## Реплицируемые таблицы

`trip_trips`, `trip_visits`, `trip_visit_plans`, `trip_visit_facts`, `trip_recipients`, `forecast_predictions`,
`monitoring_situations`, `advisory_recommendations`, `decision_decisions`, `decision_operations`.

PeerDB добавляет колонки `_peerdb_synced_at`, `_peerdb_is_deleted`, `_peerdb_version`. Все views фильтруют
`_peerdb_is_deleted = 0` и читают `FINAL` (объём стенда допускает).

## Представления `idf_analytics` (нормативно — имена и колонки)

```sql
CREATE VIEW idf_analytics.visits AS
SELECT v.id AS visit_id, v.trip_id, t.external_trip_id, t.desk_id, p.sequence,
       r.code AS recipient_code, v.recipient_id,
       p.planned_arrival_utc AS planned_arrival,
       arr.actual_arrival,
       if(isNull(arr.actual_arrival), NULL, arr.actual_arrival > p.planned_arrival_utc) AS delayed
FROM idf_raw.trip_visits AS v FINAL
JOIN idf_raw.trip_trips AS t FINAL ON t.id = v.trip_id
JOIN idf_raw.trip_visit_plans AS p FINAL ON p.visit_id = v.id AND p.plan_version = t.current_plan_version
JOIN idf_raw.trip_recipients AS r FINAL ON r.id = v.recipient_id
LEFT JOIN (
  SELECT visit_id,
         coalesce(minIf(occurred_at_utc, type = 'arrived'), minIf(occurred_at_utc, type = 'departed')) AS actual_arrival
  FROM idf_raw.trip_visit_facts FINAL WHERE _peerdb_is_deleted = 0 GROUP BY visit_id
) AS arr ON arr.visit_id = v.id
WHERE v._peerdb_is_deleted = 0;

CREATE VIEW idf_analytics.predictions AS
SELECT id AS prediction_id, visit_id, trip_id, snapshot_as_of, status, delay_probability,
       above_threshold, model_version, feature_set_version, accepted_at
FROM idf_raw.forecast_predictions FINAL
WHERE _peerdb_is_deleted = 0 AND status IN ('current','superseded');

CREATE VIEW idf_analytics.decisions  AS SELECT id, situation_id, trip_id, visit_id, kind, decided_at FROM idf_raw.decision_decisions FINAL WHERE _peerdb_is_deleted = 0;
CREATE VIEW idf_analytics.operations AS SELECT id, trip_id, visit_id, kind, state, created_at, completed_at FROM idf_raw.decision_operations FINAL WHERE _peerdb_is_deleted = 0;
CREATE VIEW idf_analytics.recommendations AS SELECT id, situation_id, visit_id, status, created_at FROM idf_raw.advisory_recommendations FINAL WHERE _peerdb_is_deleted = 0;

CREATE VIEW idf_analytics.freshness AS
SELECT 'visits' AS source, max(_peerdb_synced_at) AS synced_at FROM idf_raw.trip_visits
UNION ALL SELECT 'facts', max(_peerdb_synced_at) FROM idf_raw.trip_visit_facts
UNION ALL SELECT 'predictions', max(_peerdb_synced_at) FROM idf_raw.forecast_predictions
UNION ALL SELECT 'decisions', max(_peerdb_synced_at) FROM idf_raw.decision_decisions
UNION ALL SELECT 'operations', max(_peerdb_synced_at) FROM idf_raw.decision_operations;
```

`data_as_of` = `min(synced_at)` по источникам отчёта.

Пара «прогноз — факт» для качества: последний прогноз из `idf_analytics.predictions` с
`snapshot_as_of < actual_arrival` (`argMax(delay_probability, snapshot_as_of)`).

## Настройка (deploy)

- `deploy/peerdb/mirror.sql` — создание peer PostgreSQL, peer ClickHouse и CDC-mirror для публикации `idf_analytics`.
- `deploy/clickhouse/init/001_views.sql` — создание БД `idf_analytics` и представлений (после первой синхронизации).
- Пользователь ClickHouse для core — только `SELECT` на `idf_analytics.*`.

## Ограничения

Отставание реплики — норма; отчёты не используются для оперативных решений. При недоступности ClickHouse
оперативная часть системы продолжает работать (readyz не падает).
