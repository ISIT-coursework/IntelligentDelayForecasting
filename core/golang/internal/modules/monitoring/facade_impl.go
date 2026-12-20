package monitoring

import (
	"context"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/facade"
)

func (m Module) Situation(ctx context.Context, id string) (facade.Situation, error) {
	s, e := m.Server.Service.Get(ctx, id)
	if e != nil {
		return facade.Situation{}, e
	}
	return facade.Situation{ID: s.ID, Trip: s.Trip, Visit: s.Visit, Desk: s.Desk, Status: s.Status}, nil
}
