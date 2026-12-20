\set ON_ERROR_STOP on
\getenv source_password PEERDB_SOURCE_PASSWORD
CREATE ROLE idf_peerdb LOGIN REPLICATION PASSWORD :'source_password';
GRANT USAGE ON SCHEMA public TO idf_peerdb;
GRANT SELECT ON trip_trips, trip_visits, trip_visit_plans, trip_visit_facts, trip_recipients,
    forecast_predictions, monitoring_situations, advisory_recommendations,
    decision_decisions, decision_operations TO idf_peerdb;
