-- +goose Up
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

-- +goose Down
DROP TABLE advisory_queries;
DROP TABLE advisory_citations;
DROP TABLE advisory_recommendations;
