-- +goose Up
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

-- +goose Down
DROP TABLE trip_inbound_events;
DROP TABLE trip_snapshots;
DROP TABLE trip_positions;
DROP TABLE trip_visit_facts;
DROP TABLE trip_visit_plans;
DROP TABLE trip_visits;
DROP TABLE trip_plan_versions;
DROP TABLE trip_trips;
DROP TABLE trip_recipients;
