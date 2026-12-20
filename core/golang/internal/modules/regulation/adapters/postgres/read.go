package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
)

type Store struct {
	Pool   *pgxpool.Pool
	Writer outbox.Writer
	Bucket string
}

func (s Store) q(ctx context.Context) postgres.Querier { return postgres.QuerierFrom(ctx, s.Pool) }

const documents = `SELECT id,title,recipient_id,document_type,scope_description,created_by,created_at,updated_at,
(SELECT count(*) FROM regulation_versions WHERE document_id=d.id AND status='published'),
(SELECT count(*) FROM regulation_versions WHERE document_id=d.id AND status IN ('uploaded','indexing','indexed','index_failed')) FROM regulation_documents d `

func document(row pgx.Row) (domain.Document, error) {
	var d domain.Document
	e := row.Scan(&d.ID, &d.Title, &d.Recipient, &d.Type, &d.Scope, &d.Actor, &d.Created, &d.Updated, &d.Published, &d.Drafts)
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.NoDocument
	}
	return d, e
}

func (s Store) Document(ctx context.Context, id string, lock bool) (domain.Document, error) {
	q := documents + "WHERE id=$1"
	if lock {
		q += " FOR UPDATE"
	}
	return document(s.q(ctx).QueryRow(ctx, q, id))
}

func (s Store) List(ctx context.Context, f app.Filter) ([]domain.Document, error) {
	rows, e := s.q(ctx).Query(ctx, documents+`WHERE ($1='' OR recipient_id::text=$1) AND ($2='' OR document_type=$2) AND strpos(lower(title),lower($3))>0 AND id::text>$4 ORDER BY id LIMIT $5`, f.Recipient, f.Type, f.Query, f.After, f.Limit+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Document, error) { return document(row) })
}

const versions = `SELECT id,document_id,label,status,file_name,format,media_type,sha256,object_key,coalesce(index_job_id::text,''),coalesce(index_name,''),coalesce(index_error_code,''),coalesce(index_error_message,''),notes,uploaded_by,coalesce(published_by::text,''),coalesce(closed_by::text,''),coalesce(close_reason,''),number,index_attempt,coalesce(chunk_count,0),coalesce(page_count,0),size_bytes,effective_from,uploaded_at,effective_to,index_requested_at,index_completed_at,published_at,closed_at FROM regulation_versions `

func version(row pgx.Row) (domain.Version, error) {
	var v domain.Version
	e := row.Scan(&v.ID, &v.Doc, &v.Label, &v.Status, &v.File, &v.Format, &v.Media, &v.SHA, &v.Key, &v.Job, &v.Index, &v.Error, &v.Message, &v.Notes, &v.Uploader, &v.Publisher, &v.Closer, &v.Reason, &v.Number, &v.Attempt, &v.Chunks, &v.Pages, &v.Size, &v.From, &v.Uploaded, &v.To, &v.Requested, &v.Completed, &v.Published, &v.Closed)
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.Missing
	}
	return v, e
}

func (s Store) Version(ctx context.Context, doc, id string, lock bool) (domain.Version, error) {
	q := versions + "WHERE id=$1 AND ($2='' OR document_id::text=$2)"
	if lock {
		q += " FOR UPDATE"
	}
	return version(s.q(ctx).QueryRow(ctx, q, id, doc))
}

func (s Store) versions(ctx context.Context, query string, args ...any) ([]domain.Version, error) {
	rows, e := s.q(ctx).Query(ctx, versions+query, args...)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Version, error) { return version(row) })
}

func (s Store) Versions(ctx context.Context, f app.Filter) ([]domain.Version, error) {
	return s.versions(ctx, "WHERE document_id=$1 AND ($2::text[] IS NULL OR status=ANY($2)) AND ($3='' OR id::text<$3) ORDER BY id DESC LIMIT $4", f.Doc, f.Statuses, f.After, f.Limit+1)
}

func (s Store) Overlap(ctx context.Context, v domain.Version) ([]domain.Version, error) {
	return s.versions(ctx, "WHERE document_id=$1 AND status='published' AND daterange(effective_from,effective_to,'[]') && daterange($2,$3,'[]') FOR UPDATE", v.Doc, v.From, v.To)
}

func (s Store) Allowed(ctx context.Context, id string, at time.Time) (map[string]string, error) {
	rows, e := s.q(ctx).Query(ctx, `SELECT v.id,d.id FROM regulation_versions v JOIN regulation_documents d ON d.id=v.document_id WHERE d.recipient_id=$1 AND v.status='published' AND effective_from<=$2 AND (effective_to IS NULL OR effective_to>=$2)`, id, at)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var v, d string
		if e = rows.Scan(&v, &d); e != nil {
			return nil, e
		}
		out[v] = d
	}
	return out, rows.Err()
}

func (s Store) Expired(ctx context.Context, before time.Time) ([]domain.Result, error) {
	list, e := s.versions(ctx, "WHERE status='indexing' AND index_requested_at<$1 LIMIT 200", before)
	if e != nil {
		return nil, e
	}
	var out []domain.Result
	for _, v := range list {
		out = append(out, domain.Result{Job: v.Job, Attempt: v.Attempt, ID: v.ID, Code: "index_timeout", At: s.Writer.Clock.Now()})
	}
	return out, nil
}

func (s Store) Referenced(ctx context.Context, key string) (bool, error) {
	var ok bool
	e := s.q(ctx).QueryRow(ctx, "SELECT EXISTS(SELECT FROM regulation_versions WHERE object_key=$1)", key).Scan(&ok)
	return ok, e
}
