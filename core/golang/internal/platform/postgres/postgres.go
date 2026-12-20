package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

func Open(ctx context.Context, c config.Config) (*pgxpool.Pool, error) {
	if c.String("postgres.dsn") == "" {
		return nil, errors.New("задайте IDF_POSTGRES__DSN")
	}
	cfg, e := pgxpool.ParseConfig(c.String("postgres.dsn"))
	if e != nil {
		return nil, errors.New("неверный IDF_POSTGRES__DSN")
	}
	size, e := strconv.ParseInt(c.String("postgres.max_conns"), 10, 32)
	if e != nil {
		return nil, e
	}
	cfg.MaxConns = int32(size)
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(c.Duration("postgres.statement_timeout").Milliseconds(), 10)
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithDisableConnectionDetailsInAttributes(), otelpgx.WithDisableSQLStatementInAttributes())
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, e
	}
	if e = pool.Ping(ctx); e != nil {
		pool.Close()
		return nil, errors.New("PostgreSQL недоступен")
	}
	return pool, nil
}

type Querier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error)
}
type key struct{}

func Transaction(ctx context.Context) (pgx.Tx, bool) {
	t, ok := ctx.Value(key{}).(pgx.Tx)
	return t, ok
}

func QuerierFrom(ctx context.Context, p *pgxpool.Pool) Querier {
	if t, ok := Transaction(ctx); ok {
		return t
	}
	return p
}

type Manager struct{ Pool *pgxpool.Pool }

func (m Manager) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := Transaction(ctx); ok {
		return fn(ctx)
	}
	for attempt := 0; ; attempt++ {
		err := m.run(ctx, fn)
		var pg *pgconn.PgError
		if attempt >= 3 || !errors.As(err, &pg) || (pg.Code != "40001" && pg.Code != "40P01") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Millisecond << attempt):
		}
	}
}

func (m Manager) run(ctx context.Context, fn func(context.Context) error) error {
	t, e := m.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return e
	}
	defer func() { _ = t.Rollback(ctx) }()
	if e = fn(context.WithValue(ctx, key{}, t)); e != nil {
		return e
	}
	return t.Commit(ctx)
}
