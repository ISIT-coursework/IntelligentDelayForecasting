-- +goose Up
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

-- +goose Down
DROP TABLE regulation_issues;
DROP TABLE regulation_index_jobs;
DROP TABLE regulation_versions;
DROP TABLE regulation_documents;
