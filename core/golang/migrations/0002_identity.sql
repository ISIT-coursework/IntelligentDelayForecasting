-- +goose Up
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

-- +goose Down
DROP TABLE identity_integration_clients;
DROP TABLE identity_login_throttle;
DROP TABLE identity_sessions;
DROP TABLE identity_user_desks;
DROP TABLE identity_users;
DROP TABLE identity_desks;
