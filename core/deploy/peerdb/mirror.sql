-- Шаблон для psql, подключённого к SQL-интерфейсу PeerDB.
-- Имена узлов относятся к внутренней сети compose.
\set ON_ERROR_STOP on
\getenv source_password PEERDB_SOURCE_PASSWORD
\getenv sink_password PEERDB_SINK_PASSWORD
CREATE PEER idf_pg FROM POSTGRES WITH (
  host = 'postgres', port = '5432', database = 'idf',
  user = 'idf_peerdb', password = :'source_password'
);
CREATE PEER idf_ch FROM CLICKHOUSE WITH (
  host = 'clickhouse', port = '9000', database = 'idf_raw',
  user = 'idf_peerdb', password = :'sink_password', disable_tls = true
);

CREATE MIRROR idf_analytics_cdc FROM idf_pg TO idf_ch
FOR TABLES (
  public.trip_trips:trip_trips,
  public.trip_visits:trip_visits,
  public.trip_visit_plans:trip_visit_plans,
  public.trip_visit_facts:trip_visit_facts,
  public.trip_recipients:trip_recipients,
  public.forecast_predictions:forecast_predictions,
  public.monitoring_situations:monitoring_situations,
  public.advisory_recommendations:advisory_recommendations,
  public.decision_decisions:decision_decisions,
  public.decision_operations:decision_operations
) WITH (
  do_initial_copy = true,
  publication_name = 'idf_analytics',
  sync_interval = 10,
  synced_at_col_name = '_peerdb_synced_at',
  soft_delete_col_name = '_peerdb_is_deleted'
);
