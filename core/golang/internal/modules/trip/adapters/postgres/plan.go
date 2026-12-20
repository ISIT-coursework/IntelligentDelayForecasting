package postgres

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	db "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

const topic = "idf.trip.events.v1"

type Store struct {
	Pool                  *pgxpool.Pool
	IDs                   xid.Generator
	Writer                outbox.Writer
	MinInterval, Cooldown time.Duration
}

func (s Store) q(ctx context.Context) db.Querier { return db.QuerierFrom(ctx, s.Pool) }
func (s Store) id() string                       { return s.IDs.New().String() }
func (s Store) Claim(ctx context.Context, i app.Item, hash []byte, at time.Time) (*app.Outcome, error) {
	q := s.q(ctx)
	tag, e := q.Exec(ctx, `INSERT INTO trip_inbound_events(source,event_id,kind,payload_sha256,result,received_at)
VALUES($1,$2,$3,$4,'pending',$5) ON CONFLICT DO NOTHING`, i.Source, i.Event, i.Kind, hash, at)
	if e != nil || tag.RowsAffected() == 1 {
		return nil, e
	}
	prior := app.Outcome{Result: "duplicate"}
	e = q.QueryRow(ctx, "SELECT COALESCE(object_id::text,'') FROM trip_inbound_events WHERE source=$1 AND event_id=$2", i.Source, i.Event).Scan(&prior.Object)
	return &prior, e
}

func (s Store) Finish(ctx context.Context, i app.Item, r app.Outcome) error {
	_, e := s.q(ctx).Exec(ctx, "UPDATE trip_inbound_events SET result=$3,object_id=NULLIF($4,'')::uuid,errors=$5 WHERE source=$1 AND event_id=$2", i.Source, i.Event, r.Result, r.Object, []string{r.Code})
	return e
}

func (s Store) Plan(ctx context.Context, i app.Item, hash []byte, at time.Time) (app.Outcome, error) {
	q := s.q(ctx)
	p := *i.Plan
	p.Visits = slices.Clone(p.Visits)
	var desk string
	e := q.QueryRow(ctx, "SELECT id FROM identity_desks WHERE code=$1", p.Desk).Scan(&desk)
	if errors.Is(e, pgx.ErrNoRows) {
		return app.Outcome{Result: "invalid", Code: "unknown_desk"}, nil
	}
	if e != nil {
		return app.Outcome{}, e
	}
	// До вставки первой версии строки рейса ещё нет. Сериализуем создание по внешнему идентификатору.
	if _, e = q.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,1))", p.External); e != nil {
		return app.Outcome{}, e
	}
	var id string
	var revision, version int64
	var previous []byte
	var old domain.Plan
	e = q.QueryRow(ctx, `SELECT t.id,t.last_external_revision,t.current_plan_version,v.content_sha256,v.header
FROM trip_trips t JOIN trip_plan_versions v ON v.trip_id=t.id AND v.version=t.current_plan_version WHERE t.external_trip_id=$1 FOR UPDATE OF t`, p.External).Scan(&id, &revision, &version, &previous, &old)
	if errors.Is(e, pgx.ErrNoRows) {
		id = s.id()
	} else if e != nil {
		return app.Outcome{}, e
	}
	result, change := domain.Result(revision, p.Revision, previous, hash)
	out := app.Outcome{Object: id, Result: result}
	if !change {
		switch result {
		case "invalid":
			out.Code = "revision_content_mismatch"
		case "updated":
			_, e = q.Exec(ctx, "UPDATE trip_trips SET last_external_revision=$2,last_received_at=greatest(last_received_at,$3),updated_at=$3,version=version+1 WHERE id=$1", id, p.Revision, at)
			return out, e
		}
		return out, nil
	}
	version++
	_, e = q.Exec(ctx, `INSERT INTO trip_trips(id,external_trip_id,desk_id,status,customer_name,supplier_name,gps_provider,origin,distance_km,trip_start_utc,trip_start_tz,trip_start_raw,current_plan_version,last_external_revision,last_received_at,created_at,updated_at,version)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$15,$15,1)
ON CONFLICT(id) DO UPDATE SET desk_id=$3,status=$4,customer_name=$5,supplier_name=$6,gps_provider=$7,origin=$8,distance_km=$9,trip_start_utc=$10,trip_start_tz=$11,trip_start_raw=$12,current_plan_version=$13,last_external_revision=$14,last_received_at=greatest(trip_trips.last_received_at,$15),updated_at=$15,version=trip_trips.version+1`, id, p.External, desk, p.Status, p.Customer, p.Supplier, p.Provider, p.Origin, p.Distance, p.Start.UTC, p.Start.Zone, p.Start.Raw, version, p.Revision, at)
	if e != nil {
		return out, e
	}
	event := &events.TripPlanAccepted{TripId: id, ExternalTripId: p.External, DeskId: desk, PlanVersion: version, PreviousPlanVersion: version - 1, ExternalRevision: p.Revision, ReceivedAt: timestamppb.New(at)}
	if e = s.visits(ctx, id, &p, old, event, at); e != nil {
		return out, e
	}
	_, e = q.Exec(ctx, `INSERT INTO trip_plan_versions(trip_id,version,external_revision,source,source_event_id,received_at,content_sha256,header)
VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, version, p.Revision, i.Source, i.Event, at, hash, p)
	if e != nil {
		return out, e
	}
	_, e = q.CopyFrom(ctx, pgx.Identifier{"trip_visit_plans"}, []string{"trip_id", "plan_version", "visit_id", "sequence", "recipient_id", "location", "planned_arrival_utc", "planned_arrival_tz", "planned_arrival_raw", "window_start", "window_end"}, pgx.CopyFromSlice(len(p.Visits), func(j int) ([]any, error) {
		v := p.Visits[j]
		var start, end any
		if v.Window != nil {
			start, end = v.Window.Start, v.Window.End
		}
		return []any{id, version, v.ID, v.Seq, v.Recipient.ID, v.Location, v.Arrival.UTC, v.Arrival.Zone, v.Arrival.Raw, start, end}, nil
	}))
	if e != nil {
		return out, e
	}
	actor, _ := authctx.From(ctx)
	var actorID any
	if actor.ID != (xid.ID{}) {
		actorID = actor.ID.String()
	}
	_, e = q.Exec(ctx, `INSERT INTO audit_entries(id,action,object_type,object_id,actor_id,actor_kind,actor_role,at,summary,correlation_id) VALUES($1,'trip.plan_accepted','trip',$2,$3,$4,$5,$6,'Принят план рейса',$7)`, s.id(), id, actorID, actor.Kind, actor.Role, at, p.Event)
	if e != nil {
		return out, e
	}
	tid, e := xid.Parse(id)
	if e != nil {
		return out, e
	}
	if e = s.Writer.Add(ctx, topic, id, event, outbox.Meta{AggregateType: "trip", AggregateID: tid, AggregateVersion: version, CorrelationID: p.Event}); e != nil {
		return out, e
	}
	if p.Status == "planned" || p.Status == "in_progress" {
		_, _, e = s.SaveSnapshot(ctx, id, "plan_changed", p.Event, at)
	}
	return out, e
}

func (s Store) visits(ctx context.Context, id string, p *domain.Plan, old domain.Plan, event *events.TripPlanAccepted, at time.Time) error {
	before := map[string]domain.Visit{}
	for _, v := range old.Visits {
		before[v.External] = v
	}
	q := s.q(ctx)
	for j := range p.Visits {
		v := &p.Visits[j]
		r := &v.Recipient
		e := q.QueryRow(ctx, `INSERT INTO trip_recipients(id,code,name,reception_point_code,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$5)
ON CONFLICT(code) DO UPDATE SET name=coalesce(nullif($3,''),trip_recipients.name),reception_point_code=coalesce(nullif($4,''),trip_recipients.reception_point_code),updated_at=$5
RETURNING id,name,reception_point_code`, s.id(), r.Code, r.Name, r.Point, at).Scan(&r.ID, &r.Name, &r.Point)
		if e != nil {
			return e
		}
		prev, found := before[v.External]
		// Посещение, которое прошлая версия плана убрала (CANCELLED без факта отмены от ТМС), возвращается в PENDING.
		e = q.QueryRow(ctx, `INSERT INTO trip_visits(id,trip_id,external_visit_id,recipient_id,sequence,status,updated_at)
VALUES($1,$2,$3,$4,$5,'pending',$6) ON CONFLICT(trip_id,external_visit_id) DO UPDATE SET recipient_id=$4,sequence=$5,updated_at=$6,
status=CASE WHEN NOT $7 AND trip_visits.status='cancelled' AND NOT EXISTS(SELECT FROM trip_visit_facts f WHERE f.visit_id=trip_visits.id AND f.type='cancelled') THEN 'pending' ELSE trip_visits.status END
RETURNING id,status`, s.id(), id, v.External, r.ID, v.Seq, at, found).Scan(&v.ID, &v.Status)
		if e != nil {
			return e
		}
		if v.Slot != nil {
			v.Slot.Confirmed = at
			if e = s.Confirm(ctx, id, v.ID, *v.Slot); e != nil {
				return e
			}
		}
		if !found {
			event.AddedVisitIds = append(event.AddedVisitIds, v.ID)
		} else if changed, err := planChanged(prev, *v); err != nil {
			return err
		} else if changed {
			event.ChangedVisitIds = append(event.ChangedVisitIds, v.ID)
		}
		delete(before, v.External)
	}
	for _, removed := range old.Visits {
		if _, ok := before[removed.External]; ok {
			event.RemovedVisitIds = append(event.RemovedVisitIds, removed.ID)
			if _, e := q.Exec(ctx, "UPDATE trip_visits SET status='cancelled',updated_at=$2 WHERE id=$1", removed.ID, at); e != nil {
				return e
			}
		}
	}
	return nil
}

func planChanged(prev, next domain.Visit) (bool, error) {
	a, e := prev.PlanDigest()
	if e != nil {
		return false, e
	}
	b, e := next.PlanDigest()
	return !bytes.Equal(a, b), e
}

func (s Store) Confirm(ctx context.Context, trip, visit string, v domain.Slot) error {
	_, e := s.q(ctx).Exec(ctx, `UPDATE trip_visits SET slot_status='confirmed',slot_external_id=$3,slot_start=$4,slot_end=$5,slot_confirmed_at=$6,slot_operation_id=NULLIF($7,'')::uuid,updated_at=$6 WHERE trip_id=$1 AND id=$2 AND (slot_confirmed_at IS NULL OR slot_confirmed_at<=$6)`, trip, visit, v.External, v.Window.Start, v.Window.End, v.Confirmed, v.Operation)
	return e
}
