-- +goose Up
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

CREATE TABLE inbox_messages (
  consumer     text NOT NULL,
  event_id     uuid NOT NULL,
  processed_at timestamptz NOT NULL,
  PRIMARY KEY (consumer, event_id)
);

CREATE TABLE audit_entries (
  id uuid PRIMARY KEY, action text NOT NULL, object_type text NOT NULL, object_id uuid NOT NULL,
  actor_id uuid, actor_kind text NOT NULL, actor_role text NOT NULL DEFAULT '',
  correlation_id text NOT NULL DEFAULT '', at timestamptz NOT NULL, summary text NOT NULL, data jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_entries_object_idx ON audit_entries (object_type, object_id, at);
CREATE INDEX audit_entries_correlation_idx ON audit_entries (correlation_id, at) WHERE correlation_id <> '';
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname='idf_app') THEN
    REVOKE UPDATE, DELETE ON audit_entries FROM idf_app;
  END IF;
END $$;
-- +goose StatementEnd
CREATE INDEX outbox_key_idx ON outbox_messages(topic,message_key,created_at,id) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE audit_entries;
DROP TABLE inbox_messages;
DROP TABLE outbox_messages;
