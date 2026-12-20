package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/domain"
)

const projection = `SELECT id,request_id,trip_id,visit_id,snapshot_id,plan_version,status,event_code,coalesce(delay_probability,0),risk_threshold,above_threshold,model_version,model_sha256,feature_set_version,produced_at,accepted_at FROM forecast_predictions `

func scan(row pgx.CollectableRow) (domain.Prediction, error) {
	var p domain.Prediction
	e := row.Scan(&p.ID, &p.Request, &p.Trip, &p.Visit, &p.Snapshot, &p.Version, &p.Status, &p.Event, &p.Probability, &p.Threshold, &p.Above, &p.Model, &p.SHA, &p.FeatureSet, &p.Produced, &p.Accepted)
	return p, e
}

func (s Store) History(ctx context.Context, id, visit string, before time.Time, key string, size int) ([]domain.Prediction, error) {
	var at any
	if !before.IsZero() {
		at = before
	}
	rows, e := s.q(ctx).Query(ctx, projection+` WHERE trip_id=$1 AND visit_id=$2 AND ($3::timestamptz IS NULL OR (accepted_at,id)<($3,nullif($4,'')::uuid)) ORDER BY accepted_at DESC,id DESC LIMIT $5`, id, visit, at, key, size+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, scan)
}

func (s Store) States(ctx context.Context, id string) (map[string]domain.State, error) {
	q := s.q(ctx)
	rows, e := q.Query(ctx, `SELECT visit_id,availability,reason_code FROM forecast_visit_state WHERE trip_id=$1`, id)
	if e != nil {
		return nil, e
	}
	states, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.State, error) {
		var state domain.State
		err := row.Scan(&state.Visit, &state.Availability, &state.Reason)
		return state, err
	})
	if e != nil {
		return nil, e
	}
	out := map[string]domain.State{}
	for _, state := range states {
		out[state.Visit] = state
	}
	rows, e = q.Query(ctx, projection+" WHERE trip_id=$1 AND status='current'", id)
	if e != nil {
		return nil, e
	}
	predictions, e := pgx.CollectRows(rows, scan)
	if e != nil {
		return nil, e
	}
	for _, p := range predictions {
		state := out[p.Visit]
		state.Prediction = &p
		out[p.Visit] = state
	}
	return out, nil
}

func (s Store) At(ctx context.Context, visit string, at time.Time, predictionID string) (*domain.Prediction, error) {
	rows, e := s.q(ctx).Query(ctx, projection+" WHERE visit_id=$1 AND accepted_at<=$2 AND ($3='' OR id=nullif($3,'')::uuid) AND status IN ('current','superseded') ORDER BY accepted_at DESC,id DESC LIMIT 1", visit, at, predictionID)
	if e != nil {
		return nil, e
	}
	list, e := pgx.CollectRows(rows, scan)
	if e != nil || len(list) == 0 {
		return nil, e
	}
	return &list[0], nil
}
