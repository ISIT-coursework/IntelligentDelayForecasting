package migrations

import (
	"context"
	"embed"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var files embed.FS

func Run(ctx context.Context, pool *pgxpool.Pool, action string, w io.Writer) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	p, e := goose.NewProvider(goose.DialectPostgres, db, files)
	if e != nil {
		return e
	}
	switch action {
	case "up":
		_, e = p.Up(ctx)
	case "down 1":
		_, e = p.Down(ctx)
	case "status":
		var list []*goose.MigrationStatus
		list, e = p.Status(ctx)
		for _, m := range list {
			if _, err := fmt.Fprintln(w, m.Source.Path, m.State); err != nil {
				return err
			}
		}
	case "check":
		// При старте не даём goose создавать служебную таблицу.
		var version int64
		e = pool.QueryRow(ctx, "SELECT COALESCE(max(version_id),0) FROM goose_db_version WHERE is_applied").Scan(&version)
		sources := p.ListSources()
		if e != nil || version != sources[len(sources)-1].Version {
			return fmt.Errorf("примените миграции: core migrate up")
		}
	default:
		return fmt.Errorf("ожидается migrate up | down 1 | status")
	}
	return e
}
