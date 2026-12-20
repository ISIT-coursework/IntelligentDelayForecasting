package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
)

func (s Store) Schedule(ctx context.Context, at time.Time, interval time.Duration) error {
	return (postgres.Manager{Pool: s.Pool}).WithinTx(ctx, func(ctx context.Context) error {
		rows, e := s.q(ctx).Query(ctx, `SELECT id::text FROM trip_trips WHERE status='in_progress' AND (last_snapshot_at IS NULL OR last_snapshot_at<=$1) ORDER BY last_snapshot_at NULLS FIRST,id LIMIT 100 FOR UPDATE SKIP LOCKED`, at.Add(-interval))
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		for _, id := range ids {
			_, created, err := s.SaveSnapshot(ctx, id, "scheduled", id, at)
			if err != nil {
				return err
			}
			if !created {
				if _, err = s.q(ctx).Exec(ctx, "UPDATE trip_trips SET last_snapshot_at=$2 WHERE id=$1", id, at); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s Store) PrunePositions(ctx context.Context, before time.Time) error {
	_, e := s.Pool.Exec(ctx, "DELETE FROM trip_positions WHERE observed_at<$1", before)
	return e
}
