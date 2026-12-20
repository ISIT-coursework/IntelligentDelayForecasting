package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func (s Store) Fact(ctx context.Context, i app.Item, at time.Time) (app.Outcome, error) {
	q := s.q(ctx)
	var id, vid, status string
	e := q.QueryRow(ctx, "SELECT id FROM trip_trips WHERE external_trip_id=$1 FOR UPDATE", i.External).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return app.Outcome{Result: "unmatched", Code: "unknown_trip"}, nil
	}
	if e != nil {
		return app.Outcome{}, e
	}
	e = q.QueryRow(ctx, "SELECT id,status FROM trip_visits WHERE trip_id=$1 AND external_visit_id=$2 FOR UPDATE", id, i.Visit).Scan(&vid, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return app.Outcome{Result: "unmatched", Code: "unknown_visit"}, nil
	}
	if e != nil {
		return app.Outcome{}, e
	}
	f := i.Fact
	fid := s.id()
	next := domain.Next(status, f.Type)
	out := app.Outcome{Object: vid, Result: "created"}
	if status != "pending" && status != "arrived" {
		out.Result = "updated"
	}
	_, e = q.Exec(ctx, `INSERT INTO trip_visit_facts(id,visit_id,trip_id,type,occurred_at_utc,occurred_at_tz,occurred_at_raw,received_at,source_event_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, fid, vid, id, f.Type, f.At.UTC, f.At.Zone, f.At.Raw, at, i.Event)
	if e != nil {
		return out, e
	}
	if _, e = q.Exec(ctx, "UPDATE trip_visits SET status=$2,updated_at=$3 WHERE id=$1", vid, next, at); e != nil {
		return out, e
	}
	_, e = q.Exec(ctx, `UPDATE trip_trips SET status=CASE
WHEN status='cancelled' THEN status
WHEN NOT EXISTS(SELECT FROM trip_visits WHERE trip_id=$1 AND status IN ('pending','arrived')) THEN 'completed'
WHEN status='planned' AND $2 IN ('arrived','departed') THEN 'in_progress' ELSE status END,
last_received_at=greatest(last_received_at,$3),updated_at=$3,version=version+1 WHERE id=$1`, id, f.Type, at)
	if e != nil {
		return out, e
	}
	visit, e := xid.Parse(vid)
	if e != nil {
		return out, e
	}
	event := &events.VisitFactRecorded{TripId: id, VisitId: vid, FactId: fid, FactType: f.Type, OccurredAt: timestamppb.New(f.At.UTC), VisitStatus: next}
	if e = s.Writer.Add(ctx, topic, id, event, outbox.Meta{AggregateID: visit, AggregateType: "visit", CorrelationID: i.Event}); e != nil {
		return out, e
	}
	_, _, e = s.SaveSnapshot(ctx, id, "visit_fact", i.Event, at)
	return out, e
}

func (s Store) Position(ctx context.Context, i app.Item, at time.Time) (app.Outcome, error) {
	q := s.q(ctx)
	var id, status string
	var start time.Time
	var last *time.Time
	e := q.QueryRow(ctx, "SELECT id,status,trip_start_utc,last_snapshot_at FROM trip_trips WHERE external_trip_id=$1 FOR UPDATE", i.External).Scan(&id, &status, &start, &last)
	if errors.Is(e, pgx.ErrNoRows) {
		return app.Outcome{Result: "unmatched", Code: "unknown_trip"}, nil
	}
	if e != nil {
		return app.Outcome{}, e
	}
	p := i.Position
	if p.Observed.UTC.Before(start) {
		return app.Outcome{Result: "invalid", Code: "position_before_trip_start"}, nil
	}
	old, e := s.latest(ctx, id, nil)
	if e != nil {
		return app.Outcome{}, e
	}
	tag, e := q.Exec(ctx, `INSERT INTO trip_positions(trip_id,observed_at,observed_at_raw,lat,lon,provider,received_at,source_event_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`, id, p.Observed.UTC, p.Observed.Raw, p.Lat, p.Lon, p.Provider, at, i.Event)
	if e != nil {
		return app.Outcome{}, e
	}
	if tag.RowsAffected() == 0 {
		return app.Outcome{Result: "duplicate", Object: id}, nil
	}
	_, e = q.Exec(ctx, "UPDATE trip_trips SET last_received_at=greatest(last_received_at,$2),updated_at=$2,version=version+1 WHERE id=$1", id, at)
	if e != nil {
		return app.Outcome{}, e
	}
	if (status == "in_progress" || status == "planned") && (last == nil || at.Sub(*last) >= s.MinInterval) && (old == nil || old.Observed.UTC.Before(p.Observed.UTC)) {
		_, _, e = s.SaveSnapshot(ctx, id, "position_updated", i.Event, at)
	}
	return app.Outcome{Result: "created", Object: id}, e
}
