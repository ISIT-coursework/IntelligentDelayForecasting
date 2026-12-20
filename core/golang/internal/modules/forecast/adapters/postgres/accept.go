package postgres

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

const topic = "idf.forecast.events.v1"

type request struct {
	ID, Trip, Visit, Snapshot, FeatureSet, Status string
	Version                                       int64
	AsOf                                          time.Time
}

const columns = "id::text,trip_id::text,visit_id::text,snapshot_id::text,feature_set_version,status,plan_version,snapshot_as_of"

func (s Store) unavailable(ctx context.Context, r request, reason string) error {
	now := s.Writer.Clock.Now()
	tag, e := s.q(ctx).Exec(ctx, "UPDATE forecast_visit_state SET availability='unavailable',reason_code=$2,updated_at=$3 WHERE visit_id=$1 AND last_request_id=$4", r.Visit, reason, now, r.ID)
	if e != nil || tag.RowsAffected() == 0 {
		return e
	}
	id, e := xid.Parse(r.Visit)
	if e != nil {
		return e
	}
	return s.Writer.Add(ctx, topic, r.Trip, &events.VisitPredictionUnavailable{RequestId: r.ID, TripId: r.Trip, SnapshotId: r.Snapshot, VisitId: r.Visit, ReasonCode: reason, DetectedAt: timestamppb.New(now)}, outbox.Meta{AggregateID: id, AggregateType: "visit", CorrelationID: r.Snapshot})
}

func (s Store) Accept(ctx context.Context, v domain.Result) error {
	if _, err := xid.Parse(v.Request); err != nil {
		logger.From(ctx).WarnContext(ctx, "Пропущен результат с неверным идентификатором запроса")
		return nil //nolint:nilerr // У результата без request_id нет запроса для обновления.
	}
	q := s.q(ctx)
	now := s.Writer.Clock.Now()
	rows, e := q.Query(ctx, "SELECT "+columns+" FROM forecast_requests WHERE id=$1 FOR UPDATE", v.Request)
	if e != nil {
		return e
	}
	r, e := pgx.CollectOneRow(rows, pgx.RowToStructByPos[request])
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if r.Status != "requested" && r.Status != "superseded" {
		return nil
	}
	var current *time.Time
	var last string
	e = q.QueryRow(ctx, `SELECT p.snapshot_as_of,coalesce(s.last_request_id::text,'') FROM forecast_visit_state s LEFT JOIN forecast_predictions p ON p.id=s.current_prediction_id WHERE s.visit_id=$1 FOR UPDATE OF s`, r.Visit).Scan(&current, &last)
	if e != nil {
		return e
	}
	stale := r.Status == "superseded" || last != r.ID || current != nil && current.After(r.AsOf)
	match := v.Trip == r.Trip && v.Visit == r.Visit && v.Snapshot == r.Snapshot
	if v.Outcome != "succeeded" && match {
		if stale {
			return nil
		}
		reason := "prediction_service_unavailable"
		if v.Outcome == "invalid_input" {
			reason = "prediction_input_invalid"
		}
		if _, e = q.Exec(ctx, "UPDATE forecast_requests SET status='failed',failure_code=$2,closed_at=$3 WHERE id=$1", r.ID, v.Failure, now); e != nil {
			return e
		}
		return s.unavailable(ctx, r, reason)
	}
	status, reason := v.Validate(s.Config.Strings("forecast.accepted_model_versions"), match, stale)
	threshold := s.Config.Float64("forecast.risk_threshold")
	above := status == "current" && v.Probability >= threshold
	if status == "current" {
		if _, e = q.Exec(ctx, "UPDATE forecast_predictions SET status='superseded' WHERE visit_id=$1 AND status='current'", r.Visit); e != nil {
			return e
		}
	}
	pid := s.Writer.IDs.New().String()
	var probability any = v.Probability
	if math.IsNaN(v.Probability) || math.IsInf(v.Probability, 0) {
		probability = nil
	}
	tag, e := q.Exec(ctx, `INSERT INTO forecast_predictions(id,request_id,trip_id,visit_id,snapshot_id,plan_version,snapshot_as_of,status,reject_reason,event_code,delay_probability,risk_threshold,above_threshold,model_version,model_sha256,feature_set_version,produced_at,accepted_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18) ON CONFLICT(request_id) DO NOTHING`, pid, r.ID, r.Trip, r.Visit, r.Snapshot, r.Version, r.AsOf, status, reason, s.Config.String("forecast.event_code"), probability, threshold, above, v.Model, v.SHA, r.FeatureSet, v.Produced, now)
	if e != nil || tag.RowsAffected() == 0 || stale {
		return e
	}
	_, e = q.Exec(ctx, "UPDATE forecast_requests SET status='completed',result_prediction_id=$2,closed_at=$3 WHERE id=$1", r.ID, pid, now)
	if e != nil {
		return e
	}
	if status == "rejected_invalid" {
		return s.unavailable(ctx, r, "prediction_rejected_invalid")
	}
	if _, e = q.Exec(ctx, "UPDATE forecast_visit_state SET availability='available',reason_code='',current_prediction_id=$2,updated_at=$3 WHERE visit_id=$1", r.Visit, pid, now); e != nil {
		return e
	}
	id, e := xid.Parse(r.Visit)
	if e != nil {
		return e
	}
	return s.Writer.Add(ctx, topic, r.Trip, &events.VisitPredictionAccepted{PredictionId: pid, TripId: r.Trip, VisitId: r.Visit, SnapshotId: r.Snapshot, DelayProbability: v.Probability, AboveThreshold: above, ModelVersion: v.Model, AcceptedAt: timestamppb.New(now)}, outbox.Meta{AggregateType: "visit", AggregateID: id, CorrelationID: r.Snapshot})
}

func (s Store) Expire(ctx context.Context) error {
	return (postgres.Manager{Pool: s.Pool}).WithinTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.Writer.Clock.Now()
		rows, e := q.Query(ctx, "SELECT "+columns+" FROM forecast_requests WHERE status='requested' AND expires_at<$1 ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED", now)
		if e != nil {
			return e
		}
		list, e := pgx.CollectRows(rows, pgx.RowToStructByPos[request])
		if e != nil {
			return e
		}
		for _, r := range list {
			if _, e = q.Exec(ctx, "UPDATE forecast_requests SET status='expired',closed_at=$2,failure_code='prediction_request_expired' WHERE id=$1", r.ID, now); e != nil {
				return e
			}
			if e = s.unavailable(ctx, r, "prediction_request_expired"); e != nil {
				return e
			}
		}
		return nil
	})
}
