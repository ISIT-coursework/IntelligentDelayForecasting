package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Store struct {
	Pool   *pgxpool.Pool
	Writer outbox.Writer
}

func (s Store) q(ctx context.Context) postgres.Querier { return postgres.QuerierFrom(ctx, s.Pool) }

const (
	fields    = `id,trip_id,external_trip_id,visit_id,desk_id,recipient_id,recipient_code,recipient_name,status,priority_level,last_prediction_id,last_model_version,planned_arrival_tz,close_reason,operation_state,operation_kind,visit_sequence,priority_score,reasons,last_delay_probability,planned_arrival_utc,trip_last_received_at,opened_at,updated_at,closed_at,plan_changed_at,open_operation_ids`
	selectRow = `SELECT id,trip_id,external_trip_id,visit_id,desk_id,recipient_id,recipient_code,recipient_name,status,priority_level,coalesce(last_prediction_id::text,''),last_model_version,planned_arrival_tz,coalesce(close_reason,''),operation_state,operation_kind,visit_sequence,priority_score,reasons,last_delay_probability,planned_arrival_utc,trip_last_received_at,opened_at,updated_at,closed_at,plan_changed_at,open_operation_ids::text[] FROM monitoring_situations `
)

func scan(r pgx.Row) (domain.Situation, error) {
	var v domain.Situation
	e := r.Scan(&v.ID, &v.Trip, &v.External, &v.Visit, &v.Desk, &v.Recipient, &v.Code, &v.Name, &v.Status, &v.Level, &v.Prediction, &v.Model, &v.Zone, &v.CloseReason, &v.Operation, &v.Kind, &v.Seq, &v.Score, &v.Reasons, &v.Probability, &v.Arrival, &v.Received, &v.Opened, &v.Updated, &v.Closed, &v.Changed, &v.Operations)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, app.NotFound
	}
	return v, e
}

func (s Store) Get(ctx context.Context, id string) (domain.Situation, error) {
	return scan(s.q(ctx).QueryRow(ctx, selectRow+" WHERE id=$1", id))
}

func (s Store) Lock(ctx context.Context, visit string) (domain.Situation, error) {
	q := s.q(ctx)
	if _, e := q.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,2))", visit); e != nil {
		return domain.Situation{}, e
	}
	v, e := scan(q.QueryRow(ctx, selectRow+" WHERE visit_id=$1 AND status<>'closed' FOR UPDATE", visit))
	if errors.Is(e, app.NotFound) {
		return domain.Situation{}, nil
	}
	return v, e
}

func (s Store) List(ctx context.Context, f app.Filter) ([]domain.Situation, error) {
	rows, e := s.q(ctx).Query(ctx, selectRow+` WHERE ($1::text[] IS NULL OR desk_id::text=ANY($1)) AND status=ANY($2)
AND ($3='' OR desk_id::text=$3) AND ($4='' OR recipient_id::text=$4) AND ($5='' OR trip_id::text=$5)
AND array_position(ARRAY['low','medium','high','critical'],priority_level)>=$6
AND ($7='' OR (-priority_score,planned_arrival_utc,id)>(-$8::int,$9,nullif($7,'')::uuid))
ORDER BY priority_score DESC,planned_arrival_utc,id LIMIT $10`, f.Desks, f.Statuses, f.Desk, f.Recipient, f.Trip, f.Min, f.ID, f.Score, f.Arrival, f.Size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Situation, error) { return scan(row) })
}

func (s Store) Save(ctx context.Context, v domain.Situation, prev, cause string) error {
	q := s.q(ctx)
	fresh := v.ID == ""
	if fresh {
		v.ID = s.Writer.IDs.New().String()
	}
	if v.Operations == nil {
		v.Operations = []string{}
	}
	_, e := q.Exec(ctx, `INSERT INTO monitoring_situations(`+fields+`,version)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,nullif($11,'')::uuid,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27::text[]::uuid[],1)
ON CONFLICT(id) DO UPDATE SET desk_id=$5,recipient_id=$6,recipient_code=$7,recipient_name=$8,status=$9,priority_level=$10,last_prediction_id=nullif($11,'')::uuid,last_model_version=$12,planned_arrival_tz=$13,close_reason=$14,operation_state=$15,operation_kind=$16,visit_sequence=$17,priority_score=$18,reasons=$19,last_delay_probability=$20,planned_arrival_utc=$21,trip_last_received_at=$22,updated_at=$24,closed_at=$25,plan_changed_at=$26,open_operation_ids=$27::text[]::uuid[],version=monitoring_situations.version+1`,
		v.ID, v.Trip, v.External, v.Visit, v.Desk, v.Recipient, v.Code, v.Name, v.Status, v.Level, v.Prediction, v.Model, v.Zone, v.CloseReason, v.Operation, v.Kind, v.Seq, v.Score, v.Reasons, v.Probability, v.Arrival, v.Received, v.Opened, v.Updated, v.Closed, v.Changed, v.Operations)
	if e != nil {
		return e
	}
	_, e = q.Exec(ctx, `INSERT INTO monitoring_situation_history(id,situation_id,status,priority_score,reasons,cause_event_id,at)
VALUES($1,$2,$3,$4,$5,nullif($6,'')::uuid,$7)`, s.Writer.IDs.New().String(), v.ID, v.Status, v.Score, v.Reasons, cause, v.Updated)
	if e != nil {
		return e
	}
	var codes []string
	for _, r := range v.Reasons {
		codes = append(codes, r.Code)
	}
	var payload proto.Message
	switch {
	case fresh:
		msg := &events.SituationOpened{SituationId: v.ID, TripId: v.Trip, VisitId: v.Visit, DeskId: v.Desk, PriorityScore: v.Score, ReasonCodes: codes, OpenedAt: timestamppb.New(v.Opened)}
		msg.PriorityLevel = level(msg.PriorityLevel, v.Level)
		payload = msg
	case v.Status == "closed":
		payload = &events.SituationClosed{SituationId: v.ID, DeskId: v.Desk, CloseReason: v.CloseReason, ClosedAt: timestamppb.New(v.Updated)}
	case prev != v.Level:
		msg := &events.SituationPriorityChanged{SituationId: v.ID, DeskId: v.Desk, PriorityScore: v.Score, ReasonCodes: codes, ChangedAt: timestamppb.New(v.Updated)}
		msg.PreviousLevel = level(msg.PreviousLevel, prev)
		msg.Level = level(msg.Level, v.Level)
		payload = msg
	default:
		return nil
	}
	id, e := xid.Parse(v.ID)
	if e != nil {
		return e
	}
	return s.Writer.Add(ctx, "idf.monitoring.events.v1", v.ID, payload, outbox.Meta{AggregateID: id, AggregateType: "situation", CorrelationID: v.ID, CausationID: cause})
}

func level[T ~int32](_ T, text string) T {
	return T(map[string]int32{"low": 1, "medium": 2, "high": 3, "critical": 4}[strings.ToLower(text)])
}
