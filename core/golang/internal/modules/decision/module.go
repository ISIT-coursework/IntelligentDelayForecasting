package decision

import (
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/adapters/tms"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct{ Server grpc.Server }

func New(c config.Config, pool *pgxpool.Pool, trips app.Trips, mon app.Situations, tripAPI grpc.Trips, fc grpc.Forecast, metrics *httpclient.Metrics) Module {
	db := store.Store{Pool: pool, Writer: outbox.Writer{IDs: xid.V7{}, Clock: clock.System{}}}
	timeout := c.Duration("decision.tms.request_timeout")
	host, _ := os.Hostname()
	svc := app.Service{Trips: trips, Situations: mon, DB: db, Clock: clock.System{}, IDs: xid.V7{}, Tx: postgres.Manager{Pool: pool}, Owner: host, MaxSubmit: c.Int("decision.tms.max_submit_attempts"), MaxChecks: c.Int("decision.tms.reconcile_max_attempts"), Inline: c.Duration("decision.submit_inline_timeout"), Lease: timeout + c.Duration("decision.tms.sending_lease_margin"), Pending: c.Duration("decision.tms.pending_reconcile_interval"), TMS: tms.New(c.String("decision.tms.base_url"), c.String("decision.tms.api_key"), timeout, metrics)}
	for _, d := range c.Strings("decision.tms.reconcile_backoff") {
		delay, e := time.ParseDuration(d)
		if e == nil {
			svc.Backoff = append(svc.Backoff, delay)
		}
	}
	return Module{Server: grpc.Server{Service: svc, Trips: tripAPI, Forecast: fc}}
}
