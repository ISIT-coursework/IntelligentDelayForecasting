package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Store struct {
	Pool   *pgxpool.Pool
	Writer outbox.Writer
	Config config.Config
}

func (s Store) q(ctx context.Context) postgres.Querier { return postgres.QuerierFrom(ctx, s.Pool) }
func features(t trip.Trip, v trip.Visit) *events.VisitFeatures {
	zone, err := time.LoadLocation(v.Zone)
	if err != nil {
		zone = time.UTC
	}
	return &events.VisitFeatures{TripId: t.External, VisitId: v.External, RecipientId: v.Code, CustomerName: t.Customer, SupplierName: t.Supplier, GpsProvider: t.Provider, OriginLocation: t.Origin, DestinationLocation: v.Location, DistanceKm: t.Distance, TripStart: t.Start, PlannedEta: v.Arrival, GpsTime: t.Observed.In(zone).Format(time.RFC3339Nano), CurrentLat: t.Lat, CurrentLon: t.Lon, DestinationLat: v.Lat, DestinationLon: v.Lon}
}

func (s Store) Request(ctx context.Context, t trip.Trip, v trip.Visit, reason string) error {
	q := s.q(ctx)
	now := s.Writer.Clock.Now()
	var at time.Time
	var previous string
	e := q.QueryRow(ctx, `SELECT snapshot_as_of,snapshot_id FROM forecast_requests WHERE visit_id=$1 ORDER BY snapshot_as_of DESC,snapshot_id DESC LIMIT 1 FOR UPDATE`, v.ID).Scan(&at, &previous)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if previous == t.Snapshot || at.After(t.AsOf) {
		return nil
	}
	if _, e = q.Exec(ctx, "UPDATE forecast_requests SET status='superseded',closed_at=$2 WHERE visit_id=$1 AND status='requested'", v.ID, now); e != nil {
		return e
	}
	var request any
	availability := "not_applicable"
	if reason == "" {
		id := s.Writer.IDs.New().String()
		request = id
		availability = "pending"
		f := features(t, v)
		b, err := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(f)
		if err != nil {
			return err
		}
		expires := now.Add(s.Config.Duration("forecast.request_ttl"))
		version := s.Config.String("forecast.feature_set_version")
		_, e = q.Exec(ctx, `INSERT INTO forecast_requests(id,trip_id,visit_id,snapshot_id,plan_version,snapshot_as_of,feature_set_version,features,status,requested_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'requested',$9,$10)`, id, t.ID, v.ID, t.Snapshot, t.Version, t.AsOf, version, b, now, expires)
		if e != nil {
			return e
		}
		event := &events.VisitPredictionRequested{RequestId: id, TripId: t.ID, VisitId: v.ID, SnapshotId: t.Snapshot, PlanVersion: t.Version, FeatureSetVersion: version, Features: f, RequestedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(expires)}
		vid, err := xid.Parse(v.ID)
		if err != nil {
			return err
		}
		if e = s.Writer.Add(ctx, "idf.forecast.prediction-requests.v1", v.ID, event, outbox.Meta{AggregateID: vid, AggregateType: "visit", CorrelationID: t.Snapshot}); e != nil {
			return e
		}
	}
	_, e = q.Exec(ctx, `INSERT INTO forecast_visit_state(visit_id,trip_id,availability,reason_code,last_request_id,updated_at)
VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(visit_id) DO UPDATE SET availability=$3,reason_code=$4,last_request_id=$5,updated_at=$6`, v.ID, t.ID, availability, reason, request, now)
	return e
}
