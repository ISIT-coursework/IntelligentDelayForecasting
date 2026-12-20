package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

const tripSelect = `SELECT t.id,t.desk_id,t.status,t.current_plan_version,t.last_received_at,t.created_at,t.updated_at,p.header,t.last_external_revision
FROM trip_trips t JOIN trip_plan_versions p ON t.id=p.trip_id AND t.current_plan_version=p.version `

func scanTrip(row pgx.Row) (domain.Trip, error) {
	var t domain.Trip
	var status string
	e := row.Scan(&t.ID, &t.DeskID, &status, &t.Version, &t.Received, &t.Created, &t.Updated, &t.Plan, &t.Plan.Revision)
	if errors.Is(e, pgx.ErrNoRows) {
		return t, app.ErrTrip
	}
	t.Plan.Status = status
	for range t.Plan.Visits {
		t.Count++
	}
	return t, e
}

func (s Store) Trips(ctx context.Context, f app.Filter) ([]domain.Trip, error) {
	var key any
	if f.Key != "" {
		v, e := time.Parse(time.RFC3339Nano, f.Key)
		if e != nil {
			return nil, badCursor
		}
		key = v
	}
	rows, e := s.q(ctx).Query(ctx, tripSelect+` WHERE ($1::text[] IS NULL OR t.desk_id::text=ANY($1))
AND ($2='' OR t.desk_id::text=$2) AND ($3::text[] IS NULL OR t.status=ANY($3))
AND starts_with(t.external_trip_id,$4) AND ($5='' OR EXISTS(SELECT FROM trip_visit_plans v WHERE v.trip_id=t.id AND v.plan_version=t.current_plan_version AND v.recipient_id::text=$5))
AND ($6::timestamptz IS NULL OR (t.updated_at,t.id)<($6,NULLIF($7,'')::uuid)) ORDER BY t.updated_at DESC,t.id DESC LIMIT $8`, f.Desks, f.Desk, f.Statuses, f.Prefix, f.Recipient, key, f.ID, f.Size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Trip, error) { return scanTrip(row) })
}

func (s Store) Trip(ctx context.Context, id string) (domain.Trip, error) {
	q := s.q(ctx)
	t, e := scanTrip(q.QueryRow(ctx, tripSelect+" WHERE t.id=$1", id))
	if e != nil {
		return t, e
	}
	rows, e := q.Query(ctx, `SELECT v.id,v.status,COALESCE(v.slot_external_id,''),v.slot_start,v.slot_end,v.slot_confirmed_at,COALESCE(v.slot_operation_id::text,'')
FROM trip_visits v JOIN trip_visit_plans p ON p.visit_id=v.id WHERE p.trip_id=$1 AND p.plan_version=$2 ORDER BY p.sequence`, id, t.Version)
	if e != nil {
		return t, e
	}
	defer rows.Close()
	visits := map[string]*domain.Visit{}
	for i := range t.Plan.Visits {
		visits[t.Plan.Visits[i].ID] = &t.Plan.Visits[i]
	}
	for rows.Next() {
		var vid, status string
		var slot domain.Slot
		var start, end, confirmed *time.Time
		if e = rows.Scan(&vid, &status, &slot.External, &start, &end, &confirmed, &slot.Operation); e != nil {
			return t, e
		}
		v := visits[vid]
		if v == nil {
			return t, errors.New("нарушена связь посещения с планом")
		}
		v.Status = status
		if start != nil && end != nil && confirmed != nil {
			slot.Window = domain.Window{Start: *start, End: *end}
			slot.Confirmed = *confirmed
			v.Slot = &slot
		}
	}
	if e = rows.Err(); e != nil {
		return t, e
	}
	facts, e := q.Query(ctx, `SELECT visit_id,id,type,occurred_at_utc,occurred_at_tz,occurred_at_raw,received_at FROM trip_visit_facts WHERE trip_id=$1 ORDER BY occurred_at_utc,id`, id)
	if e != nil {
		return t, e
	}
	defer facts.Close()
	for facts.Next() {
		var vid string
		var f domain.Fact
		if e = facts.Scan(&vid, &f.ID, &f.Type, &f.At.UTC, &f.At.Zone, &f.At.Raw, &f.Received); e != nil {
			return t, e
		}
		if v := visits[vid]; v != nil {
			v.Facts = append(v.Facts, f)
		}
	}
	if e = facts.Err(); e != nil {
		return t, e
	}
	t.Last, e = s.latest(ctx, id, nil)
	return t, e
}

func (s Store) Versions(ctx context.Context, id string, n int64, c app.Cursor) ([]domain.Version, error) {
	var before int64
	if c.Key != "" {
		k, e := strconv.ParseInt(c.Key, 10, 64)
		if e != nil {
			return nil, badCursor
		}
		before = k
	}
	rows, e := s.q(ctx).Query(ctx, `SELECT version,external_revision,source,source_event_id,received_at,encode(content_sha256,'hex'),header FROM trip_plan_versions WHERE trip_id=$1 AND ($2::bigint=0 OR version=$2) AND ($3::bigint=0 OR version<$3) ORDER BY version DESC LIMIT $4`, id, n, before, c.Size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Version, error) {
		var v domain.Version
		var p domain.Plan
		err := row.Scan(&v.Number, &v.Revision, &v.Source, &v.Event, &v.Received, &v.Hash, &p)
		v.Visits = p.Visits
		return v, err
	})
}

var badCursor = apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")

const positionSelect = "SELECT lat,lon,observed_at,observed_at_raw,received_at,provider FROM trip_positions WHERE trip_id=$1 "

func scanPosition(row pgx.Row) (domain.Position, error) {
	var p domain.Position
	e := row.Scan(&p.Lat, &p.Lon, &p.Observed.UTC, &p.Observed.Raw, &p.Received, &p.Provider)
	return p, e
}

func (s Store) latest(ctx context.Context, id string, at *time.Time) (*domain.Position, error) {
	p, e := scanPosition(s.q(ctx).QueryRow(ctx, positionSelect+"AND ($2::timestamptz IS NULL OR observed_at<=$2) ORDER BY observed_at DESC LIMIT 1", id, at))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, e
}

func (s Store) Positions(ctx context.Context, id string, c app.Cursor) ([]domain.Position, error) {
	var before any
	if c.Key != "" {
		v, e := time.Parse(time.RFC3339Nano, c.Key)
		if e != nil {
			return nil, badCursor
		}
		before = v
	}
	rows, e := s.q(ctx).Query(ctx, positionSelect+"AND ($2::timestamptz IS NULL OR observed_at<$2) ORDER BY observed_at DESC LIMIT $3", id, before, c.Size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Position, error) { return scanPosition(row) })
}

func (s Store) Recipients(ctx context.Context, query string, c app.Cursor, desks []string) ([]domain.Recipient, error) {
	rows, e := s.q(ctx).Query(ctx, `SELECT id::text,code,name,reception_point_code FROM trip_recipients r WHERE (strpos(lower(code),lower($1))>0 OR strpos(lower(name),lower($1))>0) AND code>$2 AND ($3::text[] IS NULL OR EXISTS (SELECT FROM trip_visits v JOIN trip_trips t ON t.id=v.trip_id WHERE v.recipient_id=r.id AND t.desk_id::text=ANY($3))) ORDER BY code LIMIT $4`, query, c.Key, desks, c.Size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Recipient])
}
