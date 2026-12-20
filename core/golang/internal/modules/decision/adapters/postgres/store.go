package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
)

type Store struct {
	Pool   *pgxpool.Pool
	Writer outbox.Writer
}

func (s Store) q(ctx context.Context) postgres.Querier { return postgres.QuerierFrom(ctx, s.Pool) }

const selectDecision = `SELECT id,situation_id,trip_id,visit_id,plan_version,kind,coalesce(recommendation_id::text,''),recommendation_outcome,parameters,rationale,basis_citation_ids,decided_by,decided_at,idempotency_key,payload_sha256,coalesce(operation_id::text,''),desk_id FROM decision_decisions `

func decision(r pgx.Row) (domain.Decision, error) {
	var d domain.Decision
	e := r.Scan(&d.ID, &d.Situation, &d.Trip, &d.Visit, &d.Plan, &d.Kind, &d.Recommendation, &d.Outcome, &d.Params, &d.Rationale, &d.Citations, &d.Actor, &d.At, &d.Key, &d.Hash, &d.Operation, &d.Desk)
	if errors.Is(e, pgx.ErrNoRows) {
		return d, app.ErrDecision
	}
	return d, e
}

func (s Store) Decision(ctx context.Context, id string) (domain.Decision, error) {
	return decision(s.q(ctx).QueryRow(ctx, selectDecision+"WHERE id=$1", id))
}

func (s Store) Replay(ctx context.Context, user, key string) (*domain.Decision, error) {
	q := s.q(ctx)
	if _, e := q.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,3))", user+key); e != nil {
		return nil, e
	}
	v, e := decision(q.QueryRow(ctx, selectDecision+"WHERE decided_by=$1 AND idempotency_key=$2", user, key))
	if errors.Is(e, app.ErrDecision) {
		return nil, nil
	}
	return &v, e
}

func (s Store) Operation(ctx context.Context, id string, lock bool) (domain.Operation, error) {
	q := s.q(ctx)
	query := `SELECT id,decision_id,situation_id,trip_id,visit_id,desk_id,kind,state,request_id,external_idempotency_key,coalesce(external_operation_id,''),request_payload,coalesce(base_revision,0),submit_attempts,reconcile_attempts,coalesce(confirmed_slot_id,''),confirmed_start,confirmed_end,coalesce(last_error,''),next_attempt_at,sending_owner,sending_deadline,trace_parent,created_at,updated_at,completed_at FROM decision_operations WHERE id=$1`
	if lock {
		query += " FOR UPDATE"
	}
	var o domain.Operation
	e := q.QueryRow(ctx, query, id).Scan(&o.ID, &o.Decision, &o.Situation, &o.Trip, &o.Visit, &o.Desk, &o.Kind, &o.State, &o.Request, &o.Key, &o.External, &o.Payload, &o.Revision, &o.Attempts, &o.Checks, &o.Slot, &o.Start, &o.End, &o.Error, &o.Next, &o.Owner, &o.Deadline, &o.Trace, &o.Created, &o.Updated, &o.Completed)
	if errors.Is(e, pgx.ErrNoRows) {
		return o, app.ErrOperation
	}
	if e != nil || lock {
		return o, e
	}
	rows, e := q.Query(ctx, "SELECT from_state,to_state,source,reason_code,message,at FROM decision_operation_transitions WHERE operation_id=$1 ORDER BY at,id", id)
	if e != nil {
		return o, e
	}
	o.Transitions, e = pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Transition])
	return o, e
}

func (s Store) Due(ctx context.Context, dispatch bool, at time.Time) ([]string, error) {
	rows, e := s.q(ctx).Query(ctx, `SELECT id::text FROM decision_operations WHERE ($1 AND state='prepared' AND next_attempt_at<=$2) OR (NOT $1 AND (state IN ('accepted','pending','unknown') AND next_attempt_at<=$2 OR state='sending' AND sending_deadline<$2)) ORDER BY coalesce(sending_deadline,next_attempt_at) LIMIT 20 FOR UPDATE SKIP LOCKED`, dispatch, at)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s Store) Claim(ctx context.Context, event, request string) (string, bool, error) {
	q := s.q(ctx)
	tag, e := q.Exec(ctx, `INSERT INTO decision_inbound_updates(source,event_id,request_id,result,received_at) VALUES('tms',$1,$2,'pending',now()) ON CONFLICT DO NOTHING`, event, request)
	if e != nil || tag.RowsAffected() == 1 {
		return "", false, e
	}
	var id string
	e = q.QueryRow(ctx, "SELECT coalesce(operation_id::text,'') FROM decision_inbound_updates WHERE source='tms' AND event_id=$1", event).Scan(&id)
	return id, true, e
}

func (s Store) Finish(ctx context.Context, event, id, result string) error {
	_, e := s.q(ctx).Exec(ctx, "UPDATE decision_inbound_updates SET operation_id=nullif($2,'')::uuid,result=$3 WHERE source='tms' AND event_id=$1", event, id, result)
	return e
}

func (s Store) ByRequest(ctx context.Context, request string) (string, error) {
	var id string
	e := s.q(ctx).QueryRow(ctx, "SELECT id FROM decision_operations WHERE request_id=$1", request).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	return id, e
}

func (s Store) Lists(ctx context.Context, f app.Filter, ops bool) ([]string, error) {
	p, _ := authctx.From(ctx)
	if !p.CanReadAllDesks() {
		f.Desks = []string{}
		for _, id := range p.DeskIDs {
			f.Desks = append(f.Desks, id.String())
		}
	}
	var before any
	if !f.Before.IsZero() {
		before = f.Before
	}
	query := `SELECT id::text FROM decision_decisions WHERE ($1='' OR situation_id::text=$1) AND ($2='' OR trip_id::text=$2) AND ($3::timestamptz IS NULL OR (decided_at,id)<($3,nullif($4,'')::uuid)) AND ($5::text[] IS NULL OR desk_id::text=ANY($5)) ORDER BY decided_at DESC,decision_decisions.id DESC LIMIT $6`
	args := []any{f.Situation, f.Trip, before, f.ID, f.Desks, f.Size + 1}
	if ops {
		query = `SELECT id::text FROM decision_operations WHERE ($1='' OR situation_id::text=$1) AND ($2='' OR trip_id::text=$2) AND ($3::timestamptz IS NULL OR (created_at,id)<($3,nullif($4,'')::uuid)) AND ($5::text[] IS NULL OR desk_id::text=ANY($5)) AND ($6::text[] IS NULL OR state=ANY($6)) ORDER BY created_at DESC,decision_operations.id DESC LIMIT $7`
		args = append(args[:5], f.States, f.Size+1)
	}
	rows, e := s.q(ctx).Query(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s Store) Audit(ctx context.Context, d domain.Decision) ([]app.Audit, error) {
	rows, e := s.q(ctx).Query(ctx, "SELECT id::text,action,object_type,object_id::text,coalesce(actor_id::text,''),actor_role,summary,at FROM audit_entries WHERE object_id IN ($1,$2,nullif($3,'')::uuid) ORDER BY at,id", d.ID, d.Situation, d.Operation)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Audit])
}
