package identity

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/adapters/password"
	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct {
	Service app.Service
	Auth    grpc.Auth
	Cleanup func(context.Context) error
}

func New(c config.Config, pool *pgxpool.Pool) Module {
	db := store.Store{Pool: pool, IDs: xid.V7{}}
	service := app.Service{DB: db, Tx: postgres.Manager{Pool: pool}, Clock: clock.System{}, IDs: xid.V7{}, Passwords: password.Argon{}, TTL: c.Duration("identity.session_ttl"), Idle: c.Duration("identity.session_idle_timeout"), Window: c.Duration("identity.login_rate_limit.window"), Attempts: c.Int("identity.login_rate_limit.attempts"), MinLength: c.Int("identity.password_min_length")}
	return Module{service, grpc.Auth{Service: service}, db.Cleanup}
}
