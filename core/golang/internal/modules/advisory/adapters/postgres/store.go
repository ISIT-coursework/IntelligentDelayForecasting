package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Store struct {
	Pool *pgxpool.Pool
	IDs  xid.Generator
}

func (s Store) q(ctx context.Context) postgres.Querier { return postgres.QuerierFrom(ctx, s.Pool) }
func (s Store) Save(ctx context.Context, v domain.Recommendation) error {
	q := s.q(ctx)
	_, e := q.Exec(ctx, `INSERT INTO advisory_recommendations(id,situation_id,trip_id,visit_id,snapshot_id,prediction_id,plan_version,question,status,answer,actions,missing_information,warnings,discarded_citations,rag_request_id,generator_model,requested_by,created_at,latency_ms)
VALUES($1,$2,$3,$4,nullif($5,'')::uuid,nullif($6,'')::uuid,$7,$8,$9,$10,coalesce($11::jsonb,'[]'),coalesce($12::jsonb,'[]'),coalesce($13::jsonb,'[]'),$14,$15,$16,$17,$18,$19)`, v.ID, v.Situation, v.Trip, v.Visit, v.Snapshot, v.Prediction, v.Version, v.Question, v.Status, v.Text, v.Actions, v.Missing, v.Warnings, v.Discarded, v.Request, v.Model, v.Actor, v.Created, v.Latency)
	if e != nil {
		return e
	}
	for _, c := range v.Citations {
		_, e = q.Exec(ctx, `INSERT INTO advisory_citations(recommendation_id,citation_id,document_id,version_id,version_label,document_title,section_path,section_id,text) VALUES($1,$2,$3,$4,$5,$6,coalesce($7::text[],'{}'),$8,$9)`, v.ID, c.ID, c.Document, c.Version, c.Label, c.Title, c.Path, c.Section, c.Text)
		if e != nil {
			return e
		}
	}
	_, e = q.Exec(ctx, `INSERT INTO audit_entries(id,object_id,object_type,action,actor_id,actor_kind,actor_role,at,summary,correlation_id) VALUES($1,$2,'recommendation','advisory.recommendation_created',$3,'user','dispatcher',$4,'Создана рекомендация',$5)`, s.IDs.New().String(), v.ID, v.Actor, v.Created, v.Situation)
	return e
}

func (s Store) Ask(ctx context.Context, q domain.Query, a domain.Answer) error {
	p, _ := authctx.From(ctx)
	_, e := s.q(ctx).Exec(ctx, `INSERT INTO advisory_queries(id,asked_by,recipient_id,as_of,question,status,answer,citations,rag_request_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,coalesce($8::jsonb,'[]'),$9,now())`, s.IDs.New().String(), p.ID.String(), q.Recipient, q.AsOf, q.Text, a.Status, a.Text, a.Citations, a.Request)
	return e
}

func (s Store) Get(ctx context.Context, id string) (domain.Recommendation, error) {
	var v domain.Recommendation
	q := s.q(ctx)
	e := q.QueryRow(ctx, `SELECT id,situation_id,trip_id,visit_id,coalesce(snapshot_id::text,''),coalesce(prediction_id::text,''),plan_version,question,status,answer,actions,missing_information,warnings,discarded_citations,rag_request_id,generator_model,requested_by,created_at,latency_ms FROM advisory_recommendations WHERE id=$1`, id).Scan(&v.ID, &v.Situation, &v.Trip, &v.Visit, &v.Snapshot, &v.Prediction, &v.Version, &v.Question, &v.Status, &v.Text, &v.Actions, &v.Missing, &v.Warnings, &v.Discarded, &v.Request, &v.Model, &v.Actor, &v.Created, &v.Latency)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, app.Missing
	}
	if e != nil {
		return v, e
	}
	rows, e := q.Query(ctx, `SELECT citation_id,document_id::text,version_id::text,version_label,document_title,section_id,text,section_path FROM advisory_citations WHERE recommendation_id=$1 ORDER BY citation_id`, id)
	if e != nil {
		return v, e
	}
	v.Citations, e = pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Citation])
	return v, e
}

func (s Store) List(ctx context.Context, id, after string, size int) ([]domain.Recommendation, error) {
	rows, e := s.q(ctx).Query(ctx, "SELECT id::text FROM advisory_recommendations WHERE situation_id=$1 AND ($2='' OR id::text<$2) ORDER BY id DESC LIMIT $3", id, after, size+1)
	if e != nil {
		return nil, e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	var list []domain.Recommendation
	for _, key := range ids {
		r, err := s.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, nil
}
