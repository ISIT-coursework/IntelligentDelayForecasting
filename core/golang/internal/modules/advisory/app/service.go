package app

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/domain"
	fc "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/facade"
	mon "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/facade"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Situations interface {
	Situation(context.Context, string) (mon.Situation, error)
}
type Trips interface {
	Read(context.Context, string) (trip.Trip, error)
}
type Forecast interface {
	States(context.Context, string) (map[string]fc.State, error)
}
type Regulations interface {
	Allowed(context.Context, string, time.Time) (map[string]string, error)
	Report(context.Context, string, string, string, string, []string) error
}
type Recipients interface {
	Recipient(context.Context, string) (string, string, error)
}
type RAG interface {
	Call(context.Context, domain.Query, bool) (domain.Answer, error)
}
type Store interface {
	Save(context.Context, domain.Recommendation) error
	Ask(context.Context, domain.Query, domain.Answer) error
	Get(context.Context, string) (domain.Recommendation, error)
	List(context.Context, string, string, int) ([]domain.Recommendation, error)
}
type Service struct {
	DB          Store
	Trips       Trips
	Forecast    Forecast
	Situations  Situations
	Regulations Regulations
	Recipients  Recipients
	RAG         RAG
	Tx          tx.Manager
	Clock       clock.Clock
	IDs         xid.Generator
	Top         int
	Question    string
}

var Missing = apperr.New(apperr.KindNotFound, "recommendation_not_found", "Рекомендация не найдена")

func (s Service) answer(ctx context.Context, q domain.Query, search bool) (domain.Answer, error) {
	allowed, e := s.Regulations.Allowed(ctx, q.Recipient, q.AsOf)
	if e != nil {
		return domain.Answer{}, e
	}
	if len(allowed) == 0 {
		return domain.Answer{Status: "no_sources", Missing: []string{"Нет опубликованного регламента получателя, действующего на " + q.AsOf.Format(time.DateOnly)}}, nil
	}
	a, e := s.RAG.Call(ctx, q, search)
	if e != nil && !search {
		a, e = s.RAG.Call(ctx, q, true)
	}
	if e != nil {
		return domain.Answer{Status: "unavailable", Warnings: []string{"Поиск по регламентам недоступен: подтверждённых оснований нет"}}, nil //nolint:nilerr // R-06 — недоступность поиска отражается в статусе ответа.
	}
	a.Filter(allowed)
	return a, nil
}

func (s Service) Ask(ctx context.Context, q domain.Query, search bool) (domain.Answer, error) {
	code, _, e := s.Recipients.Recipient(ctx, q.Recipient)
	if e != nil {
		return domain.Answer{}, e
	}
	q.Code = code
	if q.AsOf.IsZero() {
		q.AsOf = s.Clock.Now()
	}
	if q.Top == 0 {
		q.Top = s.Top
	}
	a, e := s.answer(ctx, q, search)
	if e == nil && !search {
		e = s.DB.Ask(ctx, q, a)
	}
	return a, e
}

func (s Service) Create(ctx context.Context, id, question string, expected *time.Time) (domain.Recommendation, error) {
	var r domain.Recommendation
	start := s.Clock.Now()
	v, e := s.Situations.Situation(ctx, id)
	if e != nil {
		return r, e
	}
	if v.Status == "closed" {
		return r, apperr.New(apperr.KindPrecondition, "situation_closed", "Ситуация закрыта")
	}
	t, e := s.Trips.Read(ctx, v.Trip)
	if e != nil {
		return r, e
	}
	var visit trip.Visit
	for _, x := range t.Visits {
		if x.ID == v.Visit {
			visit = x
			break
		}
	}
	if visit.ID == "" {
		return r, apperr.New(apperr.KindNotFound, "visit_not_found", "Посещение не найдено")
	}
	zone, err := time.LoadLocation(visit.Zone)
	if err != nil {
		zone = time.UTC
	}
	eta := visit.Planned.In(zone)
	asOf := time.Date(eta.Year(), eta.Month(), eta.Day(), 0, 0, 0, 0, time.UTC)
	const layout = "2006-01-02T15:04:05"
	shipment := map[string]any{"recipient_id": visit.Code, "planned_eta": eta.Format(layout), "shipment_date": t.Started.In(zone).Format(time.DateOnly)}
	if expected != nil {
		shipment["expected_arrival"] = expected.In(zone).Format(layout)
	}
	states, e := s.Forecast.States(ctx, v.Trip)
	if e != nil {
		return r, e
	}
	state := states[v.Visit]
	if state.Availability == "available" {
		shipment["delay_probability"] = state.Probability
		r.Prediction = state.ID
		r.Snapshot = state.Snapshot
	}
	r.Question = cmp.Or(question, s.Question)
	r.Answer, e = s.answer(ctx, domain.Query{Text: r.Question, Code: visit.Code, Recipient: visit.Recipient, AsOf: asOf, Shipment: shipment, Top: s.Top}, false)
	if e != nil {
		return r, e
	}
	if state.Availability != "available" {
		r.Missing = append(r.Missing, "Актуальный прогноз недоступен")
	}
	p, _ := authctx.From(ctx)
	r.ID = s.IDs.New().String()
	r.Actor = p.ID.String()
	r.Situation = id
	r.Trip = t.ID
	r.Visit = v.Visit
	r.Version = t.Version
	r.Created = s.Clock.Now()
	r.Latency = r.Created.Sub(start).Milliseconds()
	e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.DB.Save(ctx, r); err != nil {
			return err
		}
		if r.Status == "no_sources" {
			return s.Regulations.Report(ctx, "missing_regulation", visit.Recipient, r.ID, "Нет действующего регламента", nil)
		}
		if r.Status == "conflicting_sources" {
			var versions []string
			for _, c := range r.Citations {
				versions = append(versions, c.Version)
			}
			return s.Regulations.Report(ctx, "conflicting_sources", visit.Recipient, r.ID, "Противоречащие требования", versions)
		}
		return nil
	})
	return r, e
}

func (s Service) Get(ctx context.Context, id string) (domain.Recommendation, error) {
	r, e := s.DB.Get(ctx, id)
	if e != nil {
		return r, e
	}
	if _, e = s.Situations.Situation(ctx, r.Situation); e != nil {
		var a *apperr.Error
		if errors.As(e, &a) && a.Kind == apperr.KindNotFound {
			return domain.Recommendation{}, Missing
		}
		return domain.Recommendation{}, e
	}
	return r, nil
}
