package monitoring

import (
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/transport/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct {
	Server grpc.Server
	Events kafka.Handler
}

func New(c config.Config, pool *pgxpool.Pool, trips app.Trips, fc app.Forecast, tripAPI grpc.Trips, forecastAPI grpc.Forecast) Module {
	get := func(k string) int32 { n, _ := strconv.ParseInt(c.String("monitoring."+k), 10, 32); return int32(n) }
	rules := domain.Rules{Open: get("open_threshold"), Close: get("close_threshold"), Medium: get("levels.medium"), High: get("levels.high"), Critical: get("levels.critical"), Recent: c.Duration("monitoring.rules.plan_changed.within"), Window: c.Duration("monitoring.rules.reception_window_soon.within"), Weights: map[string]int32{}}
	for _, k := range []string{"high_delay_risk", "stale_data", "prediction_unavailable", "plan_changed", "reception_window_soon", "operation_unknown_outcome", "operation_rejected", "slot_not_confirmed"} {
		rules.Weights[k] = get("rules." + k + ".weight")
	}
	svc := app.Service{Trips: trips, Forecast: fc, DB: store.Store{Pool: pool, Writer: outbox.Writer{Clock: clock.System{}, IDs: xid.V7{}}}, Clock: clock.System{}, Tx: postgres.Manager{Pool: pool}, Rules: rules, Stale: c.Duration("trip.freshness_stale_after")}
	return Module{Server: grpc.Server{Service: svc, Trips: tripAPI, Forecast: forecastAPI}, Events: kafka.Handler{Service: svc}}
}
