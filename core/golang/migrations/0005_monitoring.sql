-- +goose Up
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

-- +goose Down
DROP TABLE monitoring_situation_history;
DROP TABLE monitoring_situations;
