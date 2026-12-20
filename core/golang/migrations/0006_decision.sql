-- +goose Up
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

-- +goose Down
DROP TABLE decision_inbound_updates;
DROP TABLE decision_operation_transitions;
DROP TABLE decision_operations;
DROP TABLE decision_decisions;
