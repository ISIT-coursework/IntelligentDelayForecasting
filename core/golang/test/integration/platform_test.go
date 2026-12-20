//go:build integration || e2e

package integration

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	broker "github.com/testcontainers/testcontainers-go/modules/kafka"
	pg "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/migrations"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func database(t *testing.T) (config.Config, *pgxpool.Pool) {
	ctx := t.Context()
	db, e := pg.Run(ctx, "postgres:17-alpine", pg.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, db)
	check(t, e)
	dsn, e := db.ConnectionString(ctx, "sslmode=disable")
	check(t, e)
	t.Setenv("IDF_POSTGRES__DSN", dsn)
	t.Setenv("IDF_TRACING__ENABLED", "false")
	for _, name := range []string{"IDF_FORECAST__BRIDGE__BASE_URL", "IDF_ADVISORY__RAG_BASE_URL", "IDF_DECISION__TMS__BASE_URL"} {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	for _, name := range []string{"IDF_S3__ACCESS_KEY", "IDF_S3__SECRET_KEY", "IDF_CLICKHOUSE__DSN"} {
		t.Setenv(name, "")
	}
	c, e := config.Load("../../configs/config.example.yaml")
	check(t, e)
	pool, e := postgres.Open(ctx, c)
	check(t, e)
	t.Cleanup(pool.Close)
	if migrations.Run(ctx, pool, "check", io.Discard) == nil {
		t.Fatal("нет миграций")
	}
	for _, action := range []string{"up", "check", "down 1", "up", "status", "check"} {
		check(t, migrations.Run(ctx, pool, action, io.Discard))
	}
	return c, pool
}

func TestDelivery(t *testing.T) {
	c, pool := database(t)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	manager := postgres.Manager{Pool: pool}
	attempts := 0
	check(t, manager.WithinTx(ctx, func(ctx context.Context) error {
		attempts++
		if attempts == 1 {
			_, e := postgres.QuerierFrom(ctx, pool).Exec(ctx, "DO $$ BEGIN RAISE EXCEPTION 'retry' USING ERRCODE='40001'; END $$")
			return e
		}
		return nil
	}))
	if attempts != 2 {
		t.Fatal(attempts)
	}
	b, e := broker.Run(ctx, "confluentinc/cp-kafka:7.3.2")
	testcontainers.CleanupContainer(t, b)
	check(t, e)
	brokers, e := b.Brokers(ctx)
	check(t, e)
	check(t, c.Set("kafka.brokers", brokers))
	producer, e := kafka.New(c, kgo.AllowAutoTopicCreation())
	check(t, e)
	defer producer.Close()
	relay := outbox.Relay{Pool: pool, Producer: producer}
	writer := outbox.Writer{Clock: clock.System{}, IDs: xid.V7{}}
	const topic = "idf.trip.events.v1"
	add := func(ctx context.Context) error {
		return writer.Add(ctx, topic, "trip", &events.TripPlanAccepted{}, outbox.Meta{AggregateID: xid.V7{}.New(), AggregateType: "trip"})
	}
	if add(ctx) == nil {
		t.Fatal("без транзакции")
	}
	check(t, manager.WithinTx(ctx, add))
	check(t, relay.Flush(ctx))
	var published bool
	check(t, pool.QueryRow(ctx, "SELECT published_at IS NOT NULL FROM outbox_messages").Scan(&published))
	if !published {
		t.Fatal("не опубликовано")
	}
	_, e = pool.Exec(ctx, "UPDATE outbox_messages SET published_at=NULL")
	check(t, e)
	check(t, relay.Flush(ctx))
	check(t, manager.WithinTx(ctx, add))
	check(t, relay.Flush(ctx))
	g, e := kafka.Consumer(c, manager, "integration", topic)
	check(t, e)
	defer g.Close()
	var hits atomic.Int32
	done := errors.New("готово")
	g.Handle("idf.events.v1.TripPlanAccepted", func(_ context.Context, _ *events.EventEnvelope, _ proto.Message) error { hits.Add(1); return nil })
	group := runner.New(ctx)
	group.Go(func(ctx context.Context) error { return g.Run(ctx) })
	group.Go(func(ctx context.Context) error {
		return runner.Every(ctx, 50*time.Millisecond, func(ctx context.Context) error {
			var n int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM inbox_messages").Scan(&n); err != nil {
				return err
			}
			if n == 2 {
				return done
			}
			return nil
		})
	})
	if e = group.Wait(); !errors.Is(e, done) || hits.Load() != 2 {
		t.Fatalf("обработано %d, ошибка %v", hits.Load(), e)
	}
}

func TestJobLock(t *testing.T) {
	_, pool := database(t)
	ctx := t.Context()
	called := 0
	job := func(context.Context) error { called++; return nil }
	ok, err := postgres.TryJob(ctx, pool, "rescore", func(ctx context.Context) error {
		second, e := postgres.TryJob(ctx, pool, "rescore", job)
		if second {
			t.Fatal("два одновременных запуска")
		}
		return e
	})
	check(t, err)
	if !ok || called != 0 {
		t.Fatal(ok, called)
	}
	ok, err = postgres.TryJob(ctx, pool, "rescore", job)
	check(t, err)
	if !ok || called != 1 {
		t.Fatal(ok, called)
	}
}
