package app

import (
	"context"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type (
	Outcome struct{ Result, Object, Code string }
	Item    struct {
		Source, Event, External, Visit, Kind string
		Plan                                 *domain.Plan
		Fact                                 *domain.Fact
		Position                             *domain.Position
	}
)

type Cursor struct {
	Key  string `json:"k"`
	ID   string `json:"id"`
	Size int    `json:"-"`
}
type Filter struct {
	Cursor
	Desk, Recipient, Prefix string
	Statuses, Desks         []string
}
type Store interface {
	Claim(context.Context, Item, []byte, time.Time) (*Outcome, error)
	Finish(context.Context, Item, Outcome) error
	Plan(context.Context, Item, []byte, time.Time) (Outcome, error)
	Fact(context.Context, Item, time.Time) (Outcome, error)
	Position(context.Context, Item, time.Time) (Outcome, error)
	Trips(context.Context, Filter) ([]domain.Trip, error)
	Trip(context.Context, string) (domain.Trip, error)
	Versions(context.Context, string, int64, Cursor) ([]domain.Version, error)
	Positions(context.Context, string, Cursor) ([]domain.Position, error)
	Snapshot(context.Context, string) (domain.Snapshot, error)
	Recipients(context.Context, string, Cursor, []string) ([]domain.Recipient, error)
}
type Service struct {
	DB         Store
	Tx         tx.Manager
	Clock      clock.Clock
	StaleAfter time.Duration
}

func (s Service) Ingest(ctx context.Context, item Item, at time.Time) (Outcome, error) {
	raw, err := domain.Digest(item)
	if err != nil {
		return Outcome{}, err
	}
	var result Outcome
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if item.Position != nil {
			if !item.Position.Observed.Parse() {
				result = Outcome{Result: "invalid", Code: "invalid_time_format"}
				return nil
			}
			var e error
			result, e = s.DB.Position(ctx, item, at)
			return e
		}
		prior, e := s.DB.Claim(ctx, item, raw, at)
		if e != nil {
			return e
		}
		if prior != nil {
			result = *prior
			return nil
		}
		if item.Plan != nil {
			if code := item.Plan.Normalize(); code != "" {
				result = Outcome{Result: "invalid", Code: code}
			} else {
				hash, err := item.Plan.Hash()
				if err != nil {
					return err
				}
				result, e = s.DB.Plan(ctx, item, hash, at)
			}
		} else if item.Fact != nil && item.Fact.At.Parse() {
			result, e = s.DB.Fact(ctx, item, at)
		} else {
			result = Outcome{Result: "invalid", Code: "invalid_time_format"}
		}
		if e != nil {
			return e
		}
		return s.DB.Finish(ctx, item, result)
	})
	return result, err
}

var (
	ErrTrip     = apperr.New(apperr.KindNotFound, "trip_not_found", "Рейс не найден")
	ErrSnapshot = apperr.New(apperr.KindNotFound, "snapshot_not_found", "Снимок не найден")
)

func Desks(ctx context.Context) []string {
	p, _ := authctx.From(ctx)
	if p.CanReadAllDesks() {
		return nil
	}
	ids := []string{}
	if p.Role == "dispatcher" {
		for _, id := range p.DeskIDs {
			ids = append(ids, id.String())
		}
	}
	return ids
}

func (s Service) Trips(ctx context.Context, f Filter) ([]domain.Trip, error) {
	p, _ := authctx.From(ctx)
	if f.Desk != "" {
		id, e := xid.Parse(f.Desk)
		if e != nil || !p.CanAccessDesk(id) {
			return nil, apperr.New(apperr.KindForbidden, "desk_not_accessible", "Участок недоступен")
		}
	}
	f.Desks = Desks(ctx)
	list, e := s.DB.Trips(ctx, f)
	for i := range list {
		list[i].Stale = s.Clock.Now().Sub(list[i].Received) > s.StaleAfter
	}
	return list, e
}

func (s Service) Get(ctx context.Context, id string) (domain.Trip, error) {
	t, e := s.DB.Trip(ctx, id)
	if e != nil {
		return domain.Trip{}, e
	}
	desk, e := xid.Parse(t.DeskID)
	p, _ := authctx.From(ctx)
	if e != nil || !p.CanAccessDesk(desk) {
		return domain.Trip{}, ErrTrip
	}
	t.Stale = s.Clock.Now().Sub(t.Received) > s.StaleAfter
	return t, nil
}
