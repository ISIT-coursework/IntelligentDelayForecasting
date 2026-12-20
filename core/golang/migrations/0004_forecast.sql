-- +goose Up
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

-- +goose Down
DROP TABLE forecast_visit_state;
DROP TABLE forecast_predictions;
DROP TABLE forecast_requests;
