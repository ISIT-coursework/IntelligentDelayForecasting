package trip

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/transport/grpc"
	slots "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/transport/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	db "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct {
	Server grpc.Server
	Store  postgres.Store
}

func New(c config.Config, pool *pgxpool.Pool) Module {
	store := postgres.Store{Pool: pool, IDs: xid.V7{}, Writer: outbox.Writer{IDs: xid.V7{}, Clock: clock.System{}}, MinInterval: c.Duration("trip.snapshot.position_min_interval"), Cooldown: c.Duration("trip.snapshot.manual_cooldown")}
	svc := app.Service{DB: store, Tx: db.Manager{Pool: pool}, Clock: clock.System{}, StaleAfter: c.Duration("trip.freshness_stale_after")}
	return Module{Server: grpc.Server{Service: svc, Zone: c.String("app.default_time_zone")}, Store: store}
}

func (m Module) Register(g *kafka.ConsumerGroup) {
	g.Handle("idf.events.v1.TmsOperationStateChanged", slots.Handler(m.Store))
	g.Handle("idf.events.v1.DecisionRecorded", kafka.Ignore)
}
