package postgres

import (
	"bytes"
	"context"
	"encoding/hex"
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

func (s Store) Snapshot(ctx context.Context, id string) (domain.Snapshot, error) {
	var snap domain.Snapshot
	e := s.q(ctx).QueryRow(ctx, "SELECT content FROM trip_snapshots WHERE id=$1", id).Scan(&snap)
	if errors.Is(e, pgx.ErrNoRows) {
		return snap, app.ErrSnapshot
	}
	return snap, e
}

func (s Store) SaveSnapshot(ctx context.Context, id, reason, correlation string, at time.Time) (string, bool, error) {
	q := s.q(ctx)
	var locked string
	if e := q.QueryRow(ctx, "SELECT id FROM trip_trips WHERE id=$1 FOR UPDATE", id).Scan(&locked); e != nil {
		return "", false, e
	}
	var last string
	var previous []byte
	var when time.Time
	e := q.QueryRow(ctx, `SELECT id,content_sha256,as_of FROM trip_snapshots WHERE trip_id=$1 AND ($2!='manual' OR reason='manual') ORDER BY as_of DESC,id DESC LIMIT 1`, id, reason).Scan(&last, &previous, &when)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return "", false, e
	}
	if reason == "manual" && last != "" && at.Sub(when) < s.Cooldown {
		return last, false, nil
	}
	t, e := s.Trip(ctx, id)
	if e != nil {
		return "", false, e
	}
	if t.Last != nil && t.Last.Observed.UTC.After(at) {
		t.Last, e = s.latest(ctx, id, &at)
		if e != nil {
			return "", false, e
		}
	}
	snap := domain.Snapshot{TripID: id, Plan: t.Plan, Version: t.Version, Position: t.Last}
	hash, e := domain.Digest(snap)
	if e != nil {
		return "", false, e
	}
	if reason != "manual" && bytes.Equal(previous, hash) {
		return last, false, nil
	}
	snap.ID = s.id()
	snap.Hash = hex.EncodeToString(hash)
	snap.At = at
	snap.Reason = reason
	_, e = q.Exec(ctx, `INSERT INTO trip_snapshots(id,trip_id,plan_version,as_of,reason,content,content_sha256,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$4)`, snap.ID, id, t.Version, at, reason, snap, hash)
	if e != nil {
		return "", false, e
	}
	if _, e = q.Exec(ctx, "UPDATE trip_trips SET last_snapshot_at=$2 WHERE id=$1", id, at); e != nil {
		return "", false, e
	}
	event := &events.TripSnapshotCreated{SnapshotId: snap.ID, TripId: id, PlanVersion: t.Version, AsOf: timestamppb.New(at), Reason: reason}
	for _, v := range t.Plan.Visits {
		if v.Status == "pending" {
			event.PendingVisitIds = append(event.PendingVisitIds, v.ID)
		}
	}
	sid, e := xid.Parse(snap.ID)
	if e != nil {
		return "", false, e
	}
	e = s.Writer.Add(ctx, topic, id, event, outbox.Meta{AggregateID: sid, AggregateType: "trip_snapshot", AggregateVersion: t.Version, CorrelationID: correlation})
	return snap.ID, true, e
}
