CREATE DATABASE IF NOT EXISTS idf_analytics;

CREATE OR REPLACE VIEW idf_analytics.visits DEFINER = CURRENT_USER SQL SECURITY DEFINER AS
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
         coalesce(minOrNullIf(occurred_at_utc, type = 'arrived'), minOrNullIf(occurred_at_utc, type = 'departed')) AS actual_arrival
  FROM idf_raw.trip_visit_facts FINAL WHERE _peerdb_is_deleted = 0 GROUP BY visit_id
) AS arr ON arr.visit_id = v.id
WHERE v._peerdb_is_deleted = 0 AND t._peerdb_is_deleted = 0 AND p._peerdb_is_deleted = 0 AND r._peerdb_is_deleted = 0;

CREATE OR REPLACE VIEW idf_analytics.predictions DEFINER = CURRENT_USER SQL SECURITY DEFINER AS
SELECT id AS prediction_id, visit_id, trip_id, snapshot_as_of, status, delay_probability,
       above_threshold, model_version, feature_set_version, accepted_at
FROM idf_raw.forecast_predictions FINAL
WHERE _peerdb_is_deleted = 0 AND status IN ('current','superseded');

CREATE OR REPLACE VIEW idf_analytics.decisions DEFINER = CURRENT_USER SQL SECURITY DEFINER AS SELECT id, situation_id, trip_id, visit_id, kind, decided_at FROM idf_raw.decision_decisions FINAL WHERE _peerdb_is_deleted = 0;
CREATE OR REPLACE VIEW idf_analytics.operations DEFINER = CURRENT_USER SQL SECURITY DEFINER AS SELECT id, trip_id, visit_id, kind, state, created_at, completed_at FROM idf_raw.decision_operations FINAL WHERE _peerdb_is_deleted = 0;
CREATE OR REPLACE VIEW idf_analytics.recommendations DEFINER = CURRENT_USER SQL SECURITY DEFINER AS SELECT id, situation_id, visit_id, status, created_at FROM idf_raw.advisory_recommendations FINAL WHERE _peerdb_is_deleted = 0;

CREATE OR REPLACE VIEW idf_analytics.freshness DEFINER = CURRENT_USER SQL SECURITY DEFINER AS
SELECT 'visits' AS source, maxOrNull(_peerdb_synced_at) AS synced_at FROM idf_raw.trip_visits FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'facts', maxOrNull(_peerdb_synced_at) FROM idf_raw.trip_visit_facts FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'predictions', maxOrNull(_peerdb_synced_at) FROM idf_raw.forecast_predictions FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'decisions', maxOrNull(_peerdb_synced_at) FROM idf_raw.decision_decisions FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'operations', maxOrNull(_peerdb_synced_at) FROM idf_raw.decision_operations FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'plans', maxOrNull(_peerdb_synced_at) FROM idf_raw.trip_visit_plans FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'recipients', maxOrNull(_peerdb_synced_at) FROM idf_raw.trip_recipients FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'trips', maxOrNull(_peerdb_synced_at) FROM idf_raw.trip_trips FINAL WHERE _peerdb_is_deleted = 0
UNION ALL SELECT 'recommendations', maxOrNull(_peerdb_synced_at) FROM idf_raw.advisory_recommendations FINAL WHERE _peerdb_is_deleted = 0;
