package app

import (
	"context"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/domain"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
)

type Trips interface {
	Snapshot(context.Context, string) (trip.Trip, error)
	Manual(context.Context, string) (trip.Trip, error)
	Read(context.Context, string) (trip.Trip, error)
}
type Store interface {
	At(context.Context, string, time.Time, string) (*domain.Prediction, error)
	Request(context.Context, trip.Trip, trip.Visit, string) error
	Accept(context.Context, domain.Result) error
	States(context.Context, string) (map[string]domain.State, error)
	History(context.Context, string, string, time.Time, string, int) ([]domain.Prediction, error)
	Expire(context.Context) error
}
type Service struct {
	DB     Store
	Trips  Trips
	Clock  clock.Clock
	Tx     tx.Manager
	Method string
}

func (s Service) OnSnapshot(ctx context.Context, id string) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		t, e := s.Trips.Snapshot(ctx, id)
		if e != nil {
			return e
		}
		for _, v := range t.Visits {
			reason := domain.Reason(t.Status, v.Status, t.Observed, t.Started, v.Planned)
			if e = s.DB.Request(ctx, t, v, reason); e != nil {
				return e
			}
		}
		return nil
	})
}

func (s Service) Accept(ctx context.Context, r domain.Result) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error { return s.DB.Accept(ctx, r) })
}

func (s Service) Refresh(ctx context.Context, id string) (string, int32, error) {
	t, e := s.Trips.Manual(ctx, id)
	if e != nil {
		return "", 0, e
	}
	var n int32
	for _, v := range t.Visits {
		if domain.Reason(t.Status, v.Status, t.Observed, t.Started, v.Planned) == "" {
			n++
		}
	}
	return t.Snapshot, n, nil
}

type Forecast struct {
	Visits           []domain.State
	Pending, Covered int32
	Value            float64
	Method, Status   string
}

func (s Service) Get(ctx context.Context, id string) (Forecast, error) {
	t, e := s.Trips.Read(ctx, id)
	if e != nil {
		return Forecast{}, e
	}
	states, e := s.DB.States(ctx, id)
	if e != nil {
		return Forecast{}, e
	}
	out := Forecast{Method: s.Method, Status: "method_not_defined"}
	for _, v := range t.Visits {
		state, ok := states[v.ID]
		if !ok {
			state = domain.State{Visit: v.ID, Availability: "pending"}
			if !t.HasSnapshot {
				state.Availability = "not_applicable"
				state.Reason = "no_snapshot_yet"
			}
		}
		if v.Status == "pending" {
			out.Pending++
			if state.Prediction != nil && state.Availability == "available" {
				out.Covered++
				out.Value = max(out.Value, state.Prediction.Probability)
			}
		}
		out.Visits = append(out.Visits, state)
	}
	if s.Method == "max_visit_probability" {
		out.Status = "insufficient_data"
		if out.Covered == out.Pending && out.Pending > 0 {
			out.Status = "available"
		}
	}
	return out, nil
}

func (s Service) History(ctx context.Context, id, visit string, before time.Time, key string, size int) ([]domain.Prediction, error) {
	t, e := s.Trips.Read(ctx, id)
	if e != nil {
		return nil, e
	}
	for _, v := range t.Visits {
		if v.ID == visit {
			return s.DB.History(ctx, id, visit, before, key, size)
		}
	}
	return nil, apperr.New(apperr.KindNotFound, "visit_not_found", "Посещение не найдено")
}
