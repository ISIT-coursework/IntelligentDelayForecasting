package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/buildinfo"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/grpcserver"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/health"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tracing"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/migrations"
)

type App struct {
	Config  config.Config
	Role    string
	Log     *slog.Logger
	Pool    *pgxpool.Pool
	Metrics *prometheus.Registry
}

func Run(ctx context.Context, c config.Config, role string) (err error) {
	if !slices.Contains([]string{"api", "worker", "all"}, role) {
		return fmt.Errorf("ожидается --role api|worker|all")
	}
	var level slog.Level
	if e := level.UnmarshalText([]byte(c.String("logger.level"))); e != nil {
		return e
	}
	provider, e := tracing.Start(ctx, c)
	if e != nil {
		return e
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), c.Duration("shutdown.timeout"))
		defer cancel()
		err = errors.Join(err, provider.Close(stop))
	}()
	pool, e := postgres.Open(ctx, c)
	if e != nil {
		return e
	}
	defer pool.Close()
	if e = migrations.Run(ctx, pool, "check", io.Discard); e != nil {
		return e
	}
	a := App{c, role, logger.New(os.Stdout, level, provider.Handlers...).With("role", role), pool, prometheus.NewRegistry()}
	return a.serve(ctx)
}

func (a App) serve(ctx context.Context) (result error) {
	c := a.Config
	info := prometheus.NewGauge(prometheus.GaugeOpts{Name: "idf_build_info", Help: "Версия сборки", ConstLabels: prometheus.Labels{"commit": buildinfo.Commit, "version": buildinfo.Version}})
	info.Set(1)
	a.Metrics.MustRegister(info, outbox.NewMetrics(a.Pool))
	h := &health.Health{Role: a.Role, Checks: map[string]health.Probe{"postgres": a.Pool.Ping}}
	h.Dependencies(c)
	httpMetrics := httpclient.Register(a.Metrics)
	id := identity.New(c, a.Pool)
	trips := trip.New(c, a.Pool)
	fc := forecast.New(c, a.Pool, trips, httpMetrics)
	mon := monitoring.New(c, a.Pool, trips, fc, trips.Server, fc.Server)
	dec := decision.New(c, a.Pool, trips, mon, trips.Server, fc.Server, httpMetrics)
	reg := regulation.New(c, a.Pool, trips.Store)
	if reg.Err != nil {
		return reg.Err
	}
	if reg.Server.Service.Files != nil {
		h.Checks["s3"] = reg.Storage.Check
		if err := reg.Storage.Check(ctx); err != nil {
			return err
		}
	}
	var s *grpc.Server
	if a.Role != "worker" {
		server, e := grpcserver.New(c, a.Log, id.Service, a.Metrics)
		if e != nil {
			return e
		}
		s = server
		reports, e := analytics.New(c)
		if e != nil {
			return e
		}
		defer func() { result = errors.Join(result, reports.Store.Close()) }()
		if reports.Store.Conn != nil {
			h.Checks["clickhouse"] = reports.Store.Conn.Ping
		}
		register(s, id.Auth, trips, fc, mon, dec, reg, advisory.New(c, a.Pool, trips, trips.Store, fc, mon, reg, httpMetrics), reports.Server)
	}
	var relay *outbox.Relay
	if len(c.Strings("kafka.brokers")) > 0 {
		client, e := kafka.New(c)
		if e != nil {
			return e
		}
		defer client.Close()
		h.Checks["kafka"] = client.Ping
		if a.Role != "api" && slices.Contains(c.Strings("workers.enabled"), "outbox_relay") {
			relay = &outbox.Relay{Pool: a.Pool, Producer: client, ContinueWithin: c.Duration("tracing.continue_within")}
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	g := runner.New(ctx)
	if err := api(ctx, g, c, s, h); err != nil {
		cancel()
		return errors.Join(err, g.Wait())
	}
	if err := serveHTTP(g, c.String("metrics.addr"), promhttp.HandlerFor(a.Metrics, promhttp.HandlerOpts{}), c); err != nil {
		cancel()
		return errors.Join(err, g.Wait())
	}
	if a.Role != "api" {
		j := a.newJobs(g)
		j.start("snapshot_scheduler", time.Minute, func(ctx context.Context) error {
			return trips.Store.Schedule(ctx, clock.System{}.Now(), c.Duration("trip.snapshot.scheduled_interval"))
		})
		j.start("session_cleanup", time.Hour, id.Cleanup)
		j.start("retention", 24*time.Hour, func(ctx context.Context) error {
			if e := (outbox.Relay{Pool: a.Pool}).Cleanup(ctx); e != nil {
				return e
			}
			return trips.Store.PrunePositions(ctx, clock.System{}.Now().Add(-c.Duration("trip.positions_retention")))
		})
		if relay != nil {
			j.start("outbox_relay", 200*time.Millisecond, relay.Flush)
		}
		if err := a.workers(g, j, trips, fc, mon, dec, reg); err != nil {
			cancel()
			return errors.Join(err, g.Wait())
		}
	}
	g.Go(h.Run)
	g.Go(func(ctx context.Context) error { <-ctx.Done(); h.Stop(); return nil })
	a.Log.InfoContext(ctx, "Сервер запущен", "http", c.String("http.addr"))
	return g.Wait()
}
