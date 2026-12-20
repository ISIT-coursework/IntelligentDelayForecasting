package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

const topic = "idf.decision.events.v1"

func (s Store) audit(ctx context.Context, action, kind, id, situation string) error {
	p, ok := authctx.From(ctx)
	var actor any
	if ok {
		actor = p.ID.String()
	} else {
		p.Kind = "system"
	}
	_, e := s.q(ctx).Exec(ctx, `INSERT INTO audit_entries(id,action,object_type,object_id,actor_id,actor_kind,actor_role,correlation_id,at,summary) VALUES($1,$2,$3,$4,$5,$6,$7,$8,now(),$2)`, s.Writer.IDs.New().String(), action, kind, id, actor, p.Kind, p.Role, situation)
	return e
}

func (s Store) Insert(ctx context.Context, d domain.Decision, o *domain.Operation) error {
	q := s.q(ctx)
	if o != nil {
		var active string
		e := q.QueryRow(ctx, "SELECT id FROM decision_operations WHERE visit_id=$1 AND kind=$2 AND state NOT IN ('confirmed','rejected','failed') FOR UPDATE", o.Visit, o.Kind).Scan(&active)
		if e == nil {
			return apperr.New(apperr.KindPrecondition, "operation_in_progress", "Запрос уже обрабатывается").With(map[string]any{"operation_id": active})
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
	}
	_, e := q.Exec(ctx, `INSERT INTO decision_decisions(id,situation_id,trip_id,visit_id,plan_version,kind,recommendation_id,recommendation_outcome,parameters,rationale,basis_citation_ids,decided_by,decided_at,idempotency_key,payload_sha256,operation_id,desk_id)
VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::uuid,$8,$9,$10,$11,$12,$13,$14,$15,nullif($16,'')::uuid,$17)`, d.ID, d.Situation, d.Trip, d.Visit, d.Plan, d.Kind, d.Recommendation, d.Outcome, d.Params, d.Rationale, d.Citations, d.Actor, d.At, d.Key, d.Hash, d.Operation, d.Desk)
	if e != nil {
		return e
	}
	if e = s.audit(ctx, "decision.recorded", "decision", d.ID, d.Situation); e != nil {
		return e
	}
	if o != nil {
		headers := propagation.MapCarrier{}
		propagation.TraceContext{}.Inject(ctx, headers)
		_, e = q.Exec(ctx, `INSERT INTO decision_operations(id,decision_id,situation_id,trip_id,visit_id,desk_id,kind,state,request_id,external_idempotency_key,request_payload,base_revision,next_attempt_at,created_at,updated_at,version,trace_parent)
VALUES($1,$2,$3,$4,$5,$6,$7,'prepared',$8,$9,$10,$11,$12,$12,$12,1,$13)`, o.ID, o.Decision, o.Situation, o.Trip, o.Visit, o.Desk, o.Kind, o.Request, o.Key, o.Payload, o.Revision, o.Created, headers["traceparent"])
		if e != nil {
			return e
		}
		if e = s.audit(ctx, "tms_operation.created", "tms_operation", o.ID, o.Situation); e != nil {
			return e
		}
	}
	id, e := xid.Parse(d.ID)
	if e != nil {
		return e
	}
	msg := &events.DecisionRecorded{DecisionId: d.ID, SituationId: d.Situation, TripId: d.Trip, VisitId: d.Visit, OperationId: d.Operation, DecidedByUserId: d.Actor, DecidedAt: timestamppb.New(d.At)}
	msg.Kind = enum(msg.Kind, "DECISION_KIND_", d.Kind)
	return s.Writer.Add(ctx, topic, d.Situation, msg, outbox.Meta{AggregateID: id, AggregateType: "decision", CorrelationID: d.Situation})
}

func enum[T interface {
	~int32
	Descriptor() protoreflect.EnumDescriptor
}](v T, prefix, name string) T {
	value := v.Descriptor().Values().ByName(protoreflect.Name(prefix + strings.ToUpper(name)))
	if value == nil {
		return 0
	}
	return T(value.Number())
}

func (s Store) Save(ctx context.Context, o domain.Operation, t domain.Transition) error {
	q := s.q(ctx)
	_, e := q.Exec(ctx, `UPDATE decision_operations SET state=$2,external_operation_id=$3,submit_attempts=$4,reconcile_attempts=$5,confirmed_slot_id=$6,confirmed_start=$7,confirmed_end=$8,last_error=$9,next_attempt_at=$10,sending_owner=$11,sending_deadline=$12,updated_at=$13,completed_at=$14,version=version+1 WHERE id=$1`, o.ID, o.State, o.External, o.Attempts, o.Checks, o.Slot, o.Start, o.End, o.Error, o.Next, o.Owner, o.Deadline, o.Updated, o.Completed)
	if e != nil || t.From == t.To {
		return e
	}
	_, e = q.Exec(ctx, `INSERT INTO decision_operation_transitions(id,operation_id,from_state,to_state,source,reason_code,at) VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Writer.IDs.New().String(), o.ID, t.From, t.To, t.Source, t.Reason, t.At)
	if e != nil {
		return e
	}
	if e = s.audit(ctx, "tms_operation."+o.State, "tms_operation", o.ID, o.Situation); e != nil {
		return e
	}
	id, e := xid.Parse(o.ID)
	if e != nil {
		return e
	}
	m := &events.TmsOperationStateChanged{OperationId: o.ID, DecisionId: o.Decision, SituationId: o.Situation, TripId: o.Trip, VisitId: o.Visit, ReasonCode: t.Reason, ChangedAt: timestamppb.New(t.At), ConfirmedSlotId: o.Slot}
	m.Kind = enum(m.Kind, "OPERATION_KIND_", o.Kind)
	m.From = enum(m.From, "OPERATION_STATE_", t.From)
	m.To = enum(m.To, "OPERATION_STATE_", t.To)
	m.Source = enum(m.Source, "TRANSITION_SOURCE_", t.Source)
	if o.Start != nil && o.End != nil {
		m.ConfirmedWindowStart = timestamppb.New(*o.Start)
		m.ConfirmedWindowEnd = timestamppb.New(*o.End)
	}
	return s.Writer.Add(ctx, topic, o.Situation, m, outbox.Meta{AggregateID: id, AggregateType: "tms_operation", CorrelationID: o.Situation})
}
