# PostgreSQL: схема

PostgreSQL 17, одна БД `idf`, схема `public`. Таблицы с префиксом модуля. Миграции — goose, SQL,
`core/golang/migrations/NNNN_<module>_<описание>.sql`, встроены в бинарь. Типы: id — `uuid`; время —
`timestamptz`; даты — `date`; перечисления — `text` + `CHECK` (не `ENUM`: проще эволюция); JSON — `jsonb`.

Ниже — нормативная схема (столбцы, ограничения, индексы). Миграции ДОЛЖНЫ ей соответствовать.

## Роли БД

| Роль | Права |
| --- | --- |
| `idf_owner` | Владелец схемы, выполняет миграции |
| `idf_app` | DML на все таблицы, кроме `audit_entries`: только `INSERT, SELECT` |
| `idf_peerdb` | `REPLICATION`, `SELECT` на реплицируемые таблицы (см. clickhouse-peerdb.md) |

## platform

```sql
CREATE TABLE outbox_messages (
  id              uuid PRIMARY KEY,
  topic           text NOT NULL,
  message_key     text NOT NULL,
  event_type      text NOT NULL,
  envelope        jsonb NOT NULL,            -- protojson EventEnvelope
  headers         jsonb NOT NULL DEFAULT '{}',
  created_at      timestamptz NOT NULL,
  published_at    timestamptz,
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL,
  last_error      text
);
CREATE INDEX outbox_pending_idx ON outbox_messages (created_at) WHERE published_at IS NULL;
CREATE INDEX outbox_key_idx ON outbox_messages(topic,message_key,created_at,id) WHERE published_at IS NULL;

CREATE TABLE inbox_messages (
  consumer     text NOT NULL,
  event_id     uuid NOT NULL,
  processed_at timestamptz NOT NULL,
  PRIMARY KEY (consumer, event_id)
);
```

## identity

```sql
CREATE TABLE identity_desks (id uuid PRIMARY KEY, code text NOT NULL UNIQUE, name text NOT NULL, created_at timestamptz NOT NULL);

CREATE TABLE identity_users (
  id uuid PRIMARY KEY, login text NOT NULL UNIQUE, display_name text NOT NULL,
  role text NOT NULL CHECK (role IN ('dispatcher','analyst')),
  password_hash text NOT NULL, time_zone text NOT NULL,
  disabled_at timestamptz, created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL
);
CREATE TABLE identity_user_desks (user_id uuid REFERENCES identity_users(id), desk_id uuid REFERENCES identity_desks(id), PRIMARY KEY (user_id, desk_id));

CREATE TABLE identity_sessions (
  id uuid PRIMARY KEY, user_id uuid NOT NULL REFERENCES identity_users(id),
  token_sha256 bytea NOT NULL UNIQUE, created_at timestamptz NOT NULL, last_seen_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL, revoked_at timestamptz, user_agent text, ip inet
);
CREATE INDEX identity_sessions_user_idx ON identity_sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE identity_login_throttle (     -- лимит попыток входа, общий для всех экземпляров
  key_sha256 text NOT NULL, window_start timestamptz NOT NULL, attempts int NOT NULL,
  PRIMARY KEY (key_sha256, window_start)
);

CREATE TABLE identity_integration_clients (
  id uuid PRIMARY KEY, name text NOT NULL,
  role text NOT NULL CHECK (role IN ('tms_integration','telematics_integration')),
  key_prefix text NOT NULL, key_sha256 bytea NOT NULL UNIQUE,
  created_at timestamptz NOT NULL, revoked_at timestamptz, last_used_at timestamptz
);
```

## trip

```sql
CREATE TABLE trip_recipients (
  id uuid PRIMARY KEY, code text NOT NULL UNIQUE, name text NOT NULL DEFAULT '',
  reception_point_code text NOT NULL DEFAULT '', created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL
);

CREATE TABLE trip_trips (
  id uuid PRIMARY KEY, external_trip_id text NOT NULL UNIQUE,
  desk_id uuid NOT NULL REFERENCES identity_desks(id),
  status text NOT NULL CHECK (status IN ('planned','in_progress','completed','cancelled')),
  customer_name text NOT NULL DEFAULT '', supplier_name text NOT NULL DEFAULT '', gps_provider text NOT NULL DEFAULT '',
  origin jsonb NOT NULL,                       -- {name, lat, lon, time_zone}
  distance_km double precision NOT NULL,
  trip_start_utc timestamptz NOT NULL, trip_start_tz text NOT NULL, trip_start_raw text NOT NULL,
  current_plan_version bigint NOT NULL, last_external_revision bigint NOT NULL,
  last_received_at timestamptz NOT NULL, last_snapshot_at timestamptz,
  created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, version bigint NOT NULL
);
CREATE INDEX trip_trips_desk_updated_idx ON trip_trips (desk_id, updated_at DESC, id DESC);
CREATE INDEX trip_trips_active_received_idx ON trip_trips (last_received_at) WHERE status IN ('planned','in_progress');

CREATE TABLE trip_plan_versions (
  trip_id uuid NOT NULL REFERENCES trip_trips(id), version bigint NOT NULL,
  external_revision bigint NOT NULL, source text NOT NULL, source_event_id text NOT NULL,
  received_at timestamptz NOT NULL, content_sha256 bytea NOT NULL, header jsonb NOT NULL,
  PRIMARY KEY (trip_id, version)
);

CREATE TABLE trip_visits (
  id uuid PRIMARY KEY, trip_id uuid NOT NULL REFERENCES trip_trips(id),
  external_visit_id text NOT NULL, recipient_id uuid NOT NULL REFERENCES trip_recipients(id),
  sequence int NOT NULL,
  status text NOT NULL CHECK (status IN ('pending','arrived','completed','skipped','cancelled')),
  slot_status text NOT NULL DEFAULT 'none' CHECK (slot_status IN ('none','confirmed')),
  slot_external_id text, slot_start timestamptz, slot_end timestamptz, slot_confirmed_at timestamptz, slot_operation_id uuid,
  updated_at timestamptz NOT NULL,
  UNIQUE (trip_id, external_visit_id)
);
CREATE INDEX trip_visits_recipient_idx ON trip_visits (recipient_id);

CREATE TABLE trip_visit_plans (
  trip_id uuid NOT NULL, plan_version bigint NOT NULL, visit_id uuid NOT NULL REFERENCES trip_visits(id),
  sequence int NOT NULL, recipient_id uuid NOT NULL,
  location jsonb NOT NULL,                     -- {name, lat, lon, time_zone}
  planned_arrival_utc timestamptz NOT NULL, planned_arrival_tz text NOT NULL, planned_arrival_raw text NOT NULL,
  window_start timestamptz, window_end timestamptz,
  PRIMARY KEY (trip_id, plan_version, visit_id),
  UNIQUE (trip_id, plan_version, sequence),
  FOREIGN KEY (trip_id, plan_version) REFERENCES trip_plan_versions(trip_id, version)
);

CREATE TABLE trip_visit_facts (
  id uuid PRIMARY KEY, visit_id uuid NOT NULL REFERENCES trip_visits(id), trip_id uuid NOT NULL,
  type text NOT NULL CHECK (type IN ('arrived','unloading_started','departed','skipped','cancelled')),
  occurred_at_utc timestamptz NOT NULL, occurred_at_tz text NOT NULL, occurred_at_raw text NOT NULL,
  received_at timestamptz NOT NULL, source_event_id text NOT NULL
);
CREATE INDEX trip_visit_facts_visit_idx ON trip_visit_facts (visit_id, occurred_at_utc);

CREATE TABLE trip_positions (
  trip_id uuid NOT NULL REFERENCES trip_trips(id), observed_at timestamptz NOT NULL,
  observed_at_raw text NOT NULL, lat double precision NOT NULL, lon double precision NOT NULL,
  provider text NOT NULL DEFAULT '', received_at timestamptz NOT NULL, source_event_id text NOT NULL,
  PRIMARY KEY (trip_id, observed_at)
);

CREATE TABLE trip_snapshots (
  id uuid PRIMARY KEY, trip_id uuid NOT NULL REFERENCES trip_trips(id), plan_version bigint NOT NULL,
  as_of timestamptz NOT NULL,
  reason text NOT NULL CHECK (reason IN ('plan_changed','position_updated','visit_fact','manual','scheduled')),
  content jsonb NOT NULL, content_sha256 bytea NOT NULL, created_at timestamptz NOT NULL
);
CREATE INDEX trip_snapshots_trip_idx ON trip_snapshots (trip_id, as_of DESC);

CREATE TABLE trip_inbound_events (
  source text NOT NULL, event_id text NOT NULL, kind text NOT NULL,   -- trip_plan | visit_event | position
  payload_sha256 bytea NOT NULL, result text NOT NULL, object_id uuid, errors jsonb,
  received_at timestamptz NOT NULL, PRIMARY KEY (source, event_id)
);
```

## forecast

```sql
CREATE TABLE forecast_requests (
  id uuid PRIMARY KEY, trip_id uuid NOT NULL, visit_id uuid NOT NULL, snapshot_id uuid NOT NULL,
  plan_version bigint NOT NULL, snapshot_as_of timestamptz NOT NULL,
  feature_set_version text NOT NULL, features jsonb NOT NULL,
  status text NOT NULL CHECK (status IN ('requested','completed','failed','expired','superseded')),
  requested_at timestamptz NOT NULL, expires_at timestamptz NOT NULL, closed_at timestamptz,
  failure_code text, result_prediction_id uuid
);
CREATE INDEX forecast_requests_open_idx ON forecast_requests (visit_id) WHERE status = 'requested';
CREATE INDEX forecast_requests_expiry_idx ON forecast_requests (expires_at) WHERE status = 'requested';

CREATE TABLE forecast_predictions (
  id uuid PRIMARY KEY, request_id uuid NOT NULL REFERENCES forecast_requests(id),
  trip_id uuid NOT NULL, visit_id uuid NOT NULL, snapshot_id uuid NOT NULL, plan_version bigint NOT NULL,
  snapshot_as_of timestamptz NOT NULL,
  status text NOT NULL CHECK (status IN ('current','superseded','rejected_stale','rejected_invalid')),
  reject_reason text, event_code text NOT NULL,
  delay_probability double precision,          -- NULL допустим только для rejected_invalid
  risk_threshold double precision NOT NULL, above_threshold boolean NOT NULL DEFAULT false,
  model_version text NOT NULL, model_sha256 text NOT NULL DEFAULT '', feature_set_version text NOT NULL,
  produced_at timestamptz NOT NULL, accepted_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX forecast_predictions_request ON forecast_predictions(request_id);
CREATE UNIQUE INDEX forecast_predictions_one_current ON forecast_predictions (visit_id) WHERE status = 'current';
CREATE INDEX forecast_predictions_visit_idx ON forecast_predictions (visit_id, accepted_at DESC);

CREATE TABLE forecast_visit_state (
  visit_id uuid PRIMARY KEY, trip_id uuid NOT NULL,
  availability text NOT NULL CHECK (availability IN ('available','pending','unavailable','not_applicable')),
  reason_code text NOT NULL DEFAULT '', current_prediction_id uuid, last_request_id uuid, updated_at timestamptz NOT NULL
);
CREATE INDEX forecast_visit_state_trip_idx ON forecast_visit_state (trip_id);
```

## monitoring

```sql
CREATE TABLE monitoring_situations (
  recipient_code text NOT NULL DEFAULT '', recipient_name text NOT NULL DEFAULT '',
  operation_state text NOT NULL DEFAULT '', operation_kind text NOT NULL DEFAULT '',
  id uuid PRIMARY KEY, trip_id uuid NOT NULL, external_trip_id text NOT NULL, visit_id uuid NOT NULL,
  visit_sequence int NOT NULL, desk_id uuid NOT NULL, recipient_id uuid NOT NULL,
  status text NOT NULL CHECK (status IN ('open','decided','closed')),
  priority_score int NOT NULL, priority_level text NOT NULL CHECK (priority_level IN ('low','medium','high','critical')),
  reasons jsonb NOT NULL,                          -- [{code, message, weight}]
  last_prediction_id uuid, last_delay_probability double precision, last_model_version text NOT NULL DEFAULT '',
  planned_arrival_utc timestamptz NOT NULL, planned_arrival_tz text NOT NULL,
  trip_last_received_at timestamptz NOT NULL,
  open_operation_ids uuid[] NOT NULL DEFAULT '{}', plan_changed_at timestamptz,
  opened_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, closed_at timestamptz, close_reason text,
  version bigint NOT NULL
);
CREATE UNIQUE INDEX monitoring_one_active_per_visit ON monitoring_situations (visit_id) WHERE status <> 'closed';
CREATE INDEX monitoring_queue_idx ON monitoring_situations (desk_id, priority_score DESC, planned_arrival_utc, id) WHERE status <> 'closed';
CREATE INDEX monitoring_recipient_idx ON monitoring_situations (recipient_id) WHERE status <> 'closed';

CREATE TABLE monitoring_situation_history (
  id uuid PRIMARY KEY, situation_id uuid NOT NULL REFERENCES monitoring_situations(id),
  status text NOT NULL, priority_score int NOT NULL, reasons jsonb NOT NULL, cause_event_id uuid, at timestamptz NOT NULL
);
```

## regulation

```sql
CREATE TABLE regulation_documents (
  id uuid PRIMARY KEY, title text NOT NULL, recipient_id uuid NOT NULL REFERENCES trip_recipients(id),
  document_type text NOT NULL, scope_description text NOT NULL DEFAULT '',
  created_by uuid NOT NULL, created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL
);
CREATE INDEX regulation_documents_recipient_idx ON regulation_documents (recipient_id);

CREATE TABLE regulation_versions (
  id uuid PRIMARY KEY, document_id uuid NOT NULL REFERENCES regulation_documents(id),
  number int NOT NULL, label text NOT NULL,
  status text NOT NULL CHECK (status IN ('uploaded','indexing','index_failed','indexed','rejected','published','withdrawn')),
  effective_from date NOT NULL, effective_to date CHECK (effective_to IS NULL OR effective_to >= effective_from),
  file_name text NOT NULL, format text NOT NULL, media_type text NOT NULL, size_bytes bigint NOT NULL,
  sha256 text NOT NULL, object_key text NOT NULL,
  index_job_id uuid, index_attempt int NOT NULL DEFAULT 0, chunk_count int, page_count int, index_name text,
  index_requested_at timestamptz, index_completed_at timestamptz, index_error_code text, index_error_message text,
  notes text NOT NULL DEFAULT '',
  uploaded_by uuid NOT NULL, uploaded_at timestamptz NOT NULL,
  published_by uuid, published_at timestamptz, closed_by uuid, closed_at timestamptz, close_reason text,
  version bigint NOT NULL,
  UNIQUE (document_id, number), UNIQUE (document_id, label)
);
CREATE INDEX regulation_versions_published_idx ON regulation_versions (document_id, effective_from) WHERE status = 'published';

CREATE TABLE regulation_index_jobs (
  id uuid PRIMARY KEY, version_id uuid NOT NULL REFERENCES regulation_versions(id), attempt int NOT NULL,
  requested_at timestamptz NOT NULL, completed_at timestamptz, outcome text, error_code text,
  UNIQUE (version_id, attempt)
);

CREATE TABLE regulation_issues (
  id uuid PRIMARY KEY, kind text NOT NULL CHECK (kind IN ('conflicting_sources','missing_regulation')),
  status text NOT NULL CHECK (status IN ('open','resolved')), recipient_id uuid NOT NULL,
  version_ids uuid[] NOT NULL DEFAULT '{}', dedup_key text NOT NULL,
  detected_in_recommendation_id uuid, description text NOT NULL, detected_at timestamptz NOT NULL,
  resolved_by uuid, resolved_at timestamptz, resolution text
);
CREATE UNIQUE INDEX regulation_issues_open_dedup ON regulation_issues (dedup_key) WHERE status = 'open';
```

## advisory

```sql
CREATE TABLE advisory_recommendations (
  id uuid PRIMARY KEY, situation_id uuid NOT NULL, trip_id uuid NOT NULL, visit_id uuid NOT NULL,
  snapshot_id uuid, prediction_id uuid, plan_version bigint NOT NULL, question text NOT NULL,
  status text NOT NULL CHECK (status IN ('grounded','insufficient_context','conflicting_sources','no_sources','search_only','unavailable')),
  answer text NOT NULL DEFAULT '', actions jsonb NOT NULL DEFAULT '[]', missing_information jsonb NOT NULL DEFAULT '[]',
  warnings jsonb NOT NULL DEFAULT '[]', discarded_citations int NOT NULL DEFAULT 0,
  rag_request_id text NOT NULL DEFAULT '', generator_model text NOT NULL DEFAULT '',
  requested_by uuid NOT NULL, created_at timestamptz NOT NULL, latency_ms int NOT NULL
);
CREATE INDEX advisory_recommendations_situation_idx ON advisory_recommendations (situation_id, created_at DESC);

CREATE TABLE advisory_citations (
  recommendation_id uuid NOT NULL REFERENCES advisory_recommendations(id), citation_id text NOT NULL,
  document_id uuid NOT NULL, version_id uuid NOT NULL, version_label text NOT NULL, document_title text NOT NULL,
  section_path text[] NOT NULL, section_id text NOT NULL, text text NOT NULL,
  PRIMARY KEY (recommendation_id, citation_id)
);

CREATE TABLE advisory_queries (
  id uuid PRIMARY KEY, asked_by uuid NOT NULL, recipient_id uuid NOT NULL, as_of date NOT NULL,
  question text NOT NULL, status text NOT NULL, answer text NOT NULL DEFAULT '', citations jsonb NOT NULL DEFAULT '[]',
  rag_request_id text NOT NULL DEFAULT '', created_at timestamptz NOT NULL
);
```

## decision

```sql
CREATE TABLE decision_decisions (
  id uuid PRIMARY KEY, desk_id uuid NOT NULL, situation_id uuid NOT NULL, trip_id uuid NOT NULL, visit_id uuid NOT NULL,
  plan_version bigint NOT NULL,
  kind text NOT NULL CHECK (kind IN ('no_action','plan_change','reception_reschedule')),
  recommendation_id uuid, recommendation_outcome text NOT NULL CHECK (recommendation_outcome IN ('none','accepted','modified','rejected')),
  parameters jsonb, rationale text NOT NULL, basis_citation_ids text[] NOT NULL DEFAULT '{}',
  decided_by uuid NOT NULL, decided_at timestamptz NOT NULL,
  idempotency_key uuid NOT NULL, payload_sha256 bytea NOT NULL, operation_id uuid,
  UNIQUE (decided_by, idempotency_key)
);
CREATE INDEX decision_decisions_desk_idx ON decision_decisions (desk_id, decided_at DESC, id DESC);
CREATE INDEX decision_decisions_situation_idx ON decision_decisions (situation_id, decided_at DESC);
CREATE INDEX decision_decisions_trip_idx ON decision_decisions (trip_id, decided_at DESC);

CREATE TABLE decision_operations (
  id uuid PRIMARY KEY, decision_id uuid NOT NULL REFERENCES decision_decisions(id),
  situation_id uuid NOT NULL, trip_id uuid NOT NULL, visit_id uuid NOT NULL, desk_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('plan_change','reception_reschedule')),
  state text NOT NULL CHECK (state IN ('prepared','sending','accepted','pending','confirmed','rejected','unknown','failed')),
  request_id uuid NOT NULL UNIQUE, external_idempotency_key uuid NOT NULL UNIQUE,
  external_operation_id text, request_payload jsonb NOT NULL, base_revision bigint,
  submit_attempts int NOT NULL DEFAULT 0, reconcile_attempts int NOT NULL DEFAULT 0,
  confirmed_slot_id text, confirmed_start timestamptz, confirmed_end timestamptz,
  last_error text, next_attempt_at timestamptz,
  sending_owner text NOT NULL DEFAULT '',  -- service.instance.id экземпляра, начавшего отправку
  sending_deadline timestamptz,            -- аренда SENDING: позже — UNKNOWN(sending_lease_expired)
  trace_parent text NOT NULL DEFAULT '',   -- W3C traceparent спана создания; ссылка для спанов повтора и сверки (D-23)
  created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, completed_at timestamptz, version bigint NOT NULL
);
CREATE UNIQUE INDEX decision_one_active_op ON decision_operations (visit_id, kind)
  WHERE state NOT IN ('confirmed','rejected','failed');
CREATE INDEX decision_operations_due_idx ON decision_operations (next_attempt_at)
  WHERE state IN ('prepared','unknown','accepted','pending');
CREATE INDEX decision_operations_lease_idx ON decision_operations (sending_deadline) WHERE state = 'sending';

CREATE TABLE decision_operation_transitions (
  id uuid PRIMARY KEY, operation_id uuid NOT NULL REFERENCES decision_operations(id),
  from_state text NOT NULL, to_state text NOT NULL, source text NOT NULL,
  reason_code text NOT NULL DEFAULT '', message text NOT NULL DEFAULT '', at timestamptz NOT NULL
);
CREATE INDEX decision_transitions_op_idx ON decision_operation_transitions (operation_id, at);

CREATE TABLE decision_inbound_updates (
  source text NOT NULL, event_id text NOT NULL, request_id uuid, result text NOT NULL,
  operation_id uuid, received_at timestamptz NOT NULL, PRIMARY KEY (source, event_id)
);
```

## audit, notification

```sql
CREATE TABLE audit_entries (
  id uuid PRIMARY KEY, action text NOT NULL, object_type text NOT NULL, object_id uuid NOT NULL,
  actor_id uuid, actor_kind text NOT NULL, actor_role text NOT NULL DEFAULT '',
  correlation_id text NOT NULL DEFAULT '', at timestamptz NOT NULL, summary text NOT NULL, data jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_entries_object_idx ON audit_entries (object_type, object_id, at);
CREATE INDEX audit_entries_correlation_idx ON audit_entries (correlation_id, at) WHERE correlation_id <> '';
REVOKE UPDATE, DELETE ON audit_entries FROM idf_app;

CREATE TABLE notification_deliveries (
  event_id uuid PRIMARY KEY, channel text NOT NULL, chat_id text NOT NULL,
  status text NOT NULL CHECK (status IN ('pending','sent','failed')),
  attempts int NOT NULL DEFAULT 0, last_error text, sent_at timestamptz
);
```

## Публикация для PeerDB

```sql
CREATE PUBLICATION idf_analytics FOR TABLE
  trip_trips, trip_visits, trip_visit_plans, trip_visit_facts, trip_recipients,
  forecast_predictions, monitoring_situations,
  advisory_recommendations, decision_decisions, decision_operations;
```

Таблицы публикации ДОЛЖНЫ иметь первичный ключ. Персональные данные пользователей (`identity_*`) и
токены не реплицируются.

## Резервное копирование (R-09, PH-10)

`deploy/postgres/backup.sh`: `pg_dump -Fc` ежедневно в 02:00 на отдельный том `/backup` (хранить 7 копий);
`restore.sh`: восстановление в чистую БД + `core migrate status`. Цель: восстановление ≤ 30 мин, потеря ≤ 24 ч.
Проверка — с отключённым томом БД.
