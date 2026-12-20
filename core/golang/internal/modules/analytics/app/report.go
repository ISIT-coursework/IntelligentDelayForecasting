package app

import (
	"context"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

type Filter struct {
	From, To        time.Time
	Recipient, Desk string
}
type Cursor struct {
	At     time.Time
	ID     string
	Filter Filter
}
type Overview struct {
	Trips, Visits, Arrived, Delayed, Predictions, Above, Recommendations, Decisions int64
	Mean                                                                            float64
	Kinds, States                                                                   map[string]int64
}
type Bin struct {
	Count, Positives, TP, FP int64
	Sum, Loss                float64
}
type Model struct {
	Version string
	Bins    [10]Bin
}
type Record struct {
	Trip, External, Visit, Code, Version, State string
	Sequence, Decisions                         int32
	Planned                                     time.Time
	Actual                                      *time.Time
	Probability                                 *float64
}
type Reports interface {
	Overview(context.Context, Filter) (Overview, error)
	Quality(context.Context, Filter, string, float64) ([]Model, error)
	Records(context.Context, Filter, Cursor, int) ([]Record, error)
	Freshness(context.Context, string) (time.Time, error)
}

var Invalid = apperr.New(apperr.KindInvalid, "period_invalid", "Некорректный период")

func (f Filter) Validate(days int) error {
	if f.From.IsZero() || f.To.Before(f.From) {
		return Invalid
	}
	if !f.To.Before(f.From.AddDate(0, 0, days)) {
		return apperr.New(apperr.KindInvalid, "period_too_long", "Слишком длинный период")
	}
	return nil
}

func Unavailable(e error) error {
	return apperr.New(apperr.KindUnavailable, "dependency_unavailable", "Аналитика недоступна").With(map[string]any{"dependency": "clickhouse"}).Wrap(e)
}
