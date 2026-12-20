package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (s Store) Active(ctx context.Context, after string) ([]string, error) {
	rows, e := s.q(ctx).Query(ctx, "SELECT id::text FROM trip_trips WHERE status IN ('planned','in_progress') AND id::text>$1 ORDER BY id LIMIT 200", after)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
