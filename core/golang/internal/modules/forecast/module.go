package forecast

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/adapters/mlhttp"
	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/transport/grpc"
	handlers "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/transport/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct {
	Server grpc.Server
	Events handlers.Handler
	Model  *mlhttp.Client
	Code   string
}

func New(c config.Config, pool *pgxpool.Pool, trips app.Trips, metrics *httpclient.Metrics) Module {
	db := store.Store{Pool: pool, Writer: outbox.Writer{IDs: xid.V7{}, Clock: clock.System{}}, Config: c}
	svc := app.Service{Trips: trips, DB: db, Tx: postgres.Manager{Pool: pool}, Clock: clock.System{}, Method: c.String("forecast.trip_assessment.method")}
	return Module{Server: grpc.Server{Service: svc}, Events: handlers.Handler{Service: svc}, Model: mlhttp.New(c.String("forecast.bridge.base_url"), c.Duration("forecast.bridge.timeout"), c.Int("forecast.bridge.max_attempts"), metrics), Code: c.String("forecast.event_code")}
}

func (m Module) Bridge(sender outbox.Producer) kafka.Handler {
	b := handlers.Bridge{Clock: clock.System{}, Code: m.Code, Sender: sender, Predict: func(ctx context.Context, data []byte, expires time.Time) (float64, string, string, string) {
		r, code := m.Model.Predict(ctx, data, expires)
		if r.Probability == nil {
			return 0, "", "", code
		}
		return *r.Probability, r.Model, r.SHA, code
	}}
	return b.Handle
}
