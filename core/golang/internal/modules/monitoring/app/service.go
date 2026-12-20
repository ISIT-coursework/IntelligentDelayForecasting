package app

import (
	"context"
	"slices"
	"time"

	forecast "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/domain"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Trips interface {
	ForMonitoring(context.Context, string) (trip.Trip, error)
	Active(context.Context, string) ([]string, error)
}
type Forecast interface {
	States(context.Context, string) (map[string]forecast.State, error)
}
type Store interface {
	Lock(context.Context, string) (domain.Situation, error)
	Save(context.Context, domain.Situation, string, string) error
	List(context.Context, Filter) ([]domain.Situation, error)
	Get(context.Context, string) (domain.Situation, error)
}
type Filter struct {
	Desk, Recipient, Trip string
	Statuses, Desks       []string
	Min, Size             int
	Key
}
type Key struct {
	Score   int32     `json:"k"`
	Arrival time.Time `json:"at"`
	ID      string    `json:"id"`
}
type Event struct {
	ID, Trip, Visit, Situation, Operation, Kind, State string
	Changed                                            *time.Time
	Visits                                             []string
	Decision                                           bool
}
type Service struct {
	DB       Store
	Trips    Trips
	Forecast Forecast
	Clock    clock.Clock
	Tx       tx.Manager
	Rules    domain.Rules
	Stale    time.Duration
}

func (s Service) Rescore(ctx context.Context, ev Event) error {
	t, e := s.Trips.ForMonitoring(ctx, ev.Trip)
	if e != nil {
		return e
	}
	states, e := s.Forecast.States(ctx, t.ID)
	if e != nil {
		return e
	}
	visits := map[string]trip.Visit{}
	for _, v := range t.Visits {
		visits[v.ID] = v
	}
	ids := ev.Visits
	if ev.Visit != "" {
		ids = []string{ev.Visit}
	} else if ev.Changed == nil {
		for _, v := range t.Visits {
			ids = append(ids, v.ID)
		}
	}
	for _, id := range ids {
		e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
			v, err := s.DB.Lock(ctx, id)
			if err != nil {
				return err
			}
			if ev.Situation != "" && v.ID != ev.Situation {
				return nil
			}
			prev := v.Level
			now := s.Clock.Now()
			visit, ok := visits[id]
			if !ok {
				if v.ID == "" {
					return nil
				}
				v.VisitStatus = "cancelled"
			} else {
				v.Trip = t.ID
				v.External = t.External
				v.Desk = t.Desk
				v.Visit = id
				v.Seq = visit.Sequence
				v.Recipient = visit.Recipient
				v.Code = visit.Code
				v.Name = visit.Name
				v.Arrival = visit.Planned
				v.Zone = visit.Zone
				v.VisitStatus = visit.Status
			}
			v.Received = t.Received
			v.Stale = t.Stale
			v.TripStatus = t.Status
			p := states[id]
			v.Prediction = p.ID
			v.Model = p.Model
			v.Probability = p.Probability
			v.Availability = p.Availability
			v.Failure = p.Reason
			v.Above = p.Above
			v.Threshold = p.Threshold
			if ev.Changed != nil {
				v.Changed = ev.Changed
			}
			if ev.Decision {
				if ev.Operation == "" {
					v.Close("decision_without_operation", now)
				} else {
					v.Status = "decided"
					v.Operations = append(v.Operations, ev.Operation)
					v.Operation = "prepared"
				}
			}
			if ev.State != "" {
				v.Operation = ev.State
				v.Kind = ev.Kind
				if ev.State == "confirmed" || ev.State == "failed" || ev.State == "rejected" {
					v.Operations = slices.DeleteFunc(v.Operations, func(op string) bool { return op == ev.Operation })
					if len(v.Operations) == 0 {
						if ev.State == "confirmed" {
							v.Close("operation_completed", now)
						} else {
							v.Status = "open"
						}
					}
				}
			}
			v.Evaluate(s.Rules, now)
			if v.Status == "" {
				return nil
			}
			return s.DB.Save(ctx, v, prev, ev.ID)
		})
		if e != nil {
			return e
		}
	}
	return nil
}

func (s Service) Tick(ctx context.Context) error {
	after := ""
	for {
		ids, e := s.Trips.Active(ctx, after)
		if e != nil {
			return e
		}
		for _, id := range ids {
			if e = s.Rescore(ctx, Event{Trip: id}); e != nil {
				return e
			}
			after = id
		}
		if len(ids) < 200 {
			return nil
		}
	}
}

var NotFound = apperr.New(apperr.KindNotFound, "situation_not_found", "Ситуация не найдена")

func (s Service) Get(ctx context.Context, id string) (domain.Situation, error) {
	v, e := s.DB.Get(ctx, id)
	if e != nil {
		return domain.Situation{}, e
	}
	p, _ := authctx.From(ctx)
	desk, e := xid.Parse(v.Desk)
	if e != nil || !p.CanAccessDesk(desk) {
		return domain.Situation{}, NotFound
	}
	v.Stale = s.Clock.Now().Sub(v.Received) > s.Stale
	return v, nil
}

func (s Service) List(ctx context.Context, f Filter) ([]domain.Situation, error) {
	p, _ := authctx.From(ctx)
	if !p.CanReadAllDesks() {
		f.Desks = []string{}
		for _, id := range p.DeskIDs {
			f.Desks = append(f.Desks, id.String())
		}
		if f.Desk != "" && !slices.Contains(f.Desks, f.Desk) {
			return nil, apperr.New(apperr.KindForbidden, "desk_not_accessible", "Участок недоступен")
		}
	}
	if len(f.Statuses) == 0 {
		f.Statuses = []string{"open", "decided"}
	}
	list, e := s.DB.List(ctx, f)
	for i := range list {
		list[i].Stale = s.Clock.Now().Sub(list[i].Received) > s.Stale
	}
	return list, e
}
