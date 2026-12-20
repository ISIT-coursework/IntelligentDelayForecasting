package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
)

func (s Store) Lock(ctx context.Context, id string) error {
	e := s.q(ctx).QueryRow(ctx, "SELECT id FROM trip_trips WHERE id=$1 FOR UPDATE", id).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return app.ErrTrip
	}
	return e
}

func (s Store) HasSnapshot(ctx context.Context, id string) (bool, error) {
	var yes bool
	e := s.q(ctx).QueryRow(ctx, "SELECT EXISTS(SELECT FROM trip_snapshots WHERE trip_id=$1)", id).Scan(&yes)
	return yes, e
}
