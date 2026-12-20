package forecast

import (
	"context"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/facade"
)

func (m Module) States(ctx context.Context, id string) (map[string]facade.State, error) {
	states, e := m.Server.Service.DB.States(ctx, id)
	if e != nil {
		return nil, e
	}
	out := map[string]facade.State{}
	for k, v := range states {
		x := facade.State{Availability: v.Availability, Reason: v.Reason}
		if p := v.Prediction; p != nil {
			x.Snapshot = p.Snapshot
			x.Model = p.Model
			x.ID = p.ID
			x.Probability = &p.Probability
			x.Threshold = p.Threshold
			x.Above = p.Above
		}
		out[k] = x
	}
	return out, nil
}
