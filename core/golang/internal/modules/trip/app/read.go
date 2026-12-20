package app

import (
	"context"
	"errors"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
)

func (s Service) Versions(ctx context.Context, id string, n int64, c Cursor) ([]domain.Version, error) {
	if _, e := s.Get(ctx, id); e != nil {
		return nil, e
	}
	return s.DB.Versions(ctx, id, n, c)
}

func (s Service) Positions(ctx context.Context, id string, c Cursor) ([]domain.Position, error) {
	if _, e := s.Get(ctx, id); e != nil {
		return nil, e
	}
	return s.DB.Positions(ctx, id, c)
}

func (s Service) Snapshot(ctx context.Context, id string) (domain.Snapshot, error) {
	snap, e := s.DB.Snapshot(ctx, id)
	if e != nil {
		return domain.Snapshot{}, e
	}
	if _, e = s.Get(ctx, snap.TripID); errors.Is(e, ErrTrip) {
		return domain.Snapshot{}, ErrSnapshot
	} else if e != nil {
		return domain.Snapshot{}, e
	}
	return snap, nil
}
