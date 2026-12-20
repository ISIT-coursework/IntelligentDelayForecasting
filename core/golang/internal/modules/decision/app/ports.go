package app

import (
	"context"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	mon "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/facade"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Trips interface {
	ForDecision(context.Context, string) (trip.Trip, error)
	Read(context.Context, string) (trip.Trip, error)
}
type Situations interface {
	Situation(context.Context, string) (mon.Situation, error)
}
type TMS interface {
	Call(context.Context, domain.Operation, bool) domain.Update
}
type Filter struct {
	Trip, Situation, ID string
	States, Desks       []string
	Before              time.Time
	Size                int
}
type Audit struct {
	ID, Action, Object, Target, Actor, Role, Summary string
	At                                               time.Time
}
type Store interface {
	Replay(context.Context, string, string) (*domain.Decision, error)
	Insert(context.Context, domain.Decision, *domain.Operation) error
	Operation(context.Context, string, bool) (domain.Operation, error)
	Decision(context.Context, string) (domain.Decision, error)
	Save(context.Context, domain.Operation, domain.Transition) error
	Due(context.Context, bool, time.Time) ([]string, error)
	Lists(context.Context, Filter, bool) ([]string, error)
	Claim(context.Context, string, string) (string, bool, error)
	Finish(context.Context, string, string, string) error
	ByRequest(context.Context, string) (string, error)
	Audit(context.Context, domain.Decision) ([]Audit, error)
}
type Service struct {
	Advisory interface {
		Basis(context.Context, string) (string, []string, error)
	}
	DB                     Store
	Trips                  Trips
	Situations             Situations
	TMS                    TMS
	Clock                  clock.Clock
	Tx                     tx.Manager
	IDs                    xid.Generator
	Inline, Lease, Pending time.Duration
	Backoff                []time.Duration
	MaxSubmit, MaxChecks   int
	Owner                  string
}

var (
	ErrOperation = apperr.New(apperr.KindNotFound, "operation_not_found", "Операция не найдена")
	ErrDecision  = apperr.New(apperr.KindNotFound, "decision_not_found", "Решение не найдено")
	ErrReconcile = apperr.New(apperr.KindPrecondition, "operation_not_reconcilable", "Сверка недоступна для текущего состояния")
)
