package kafka

import (
	"context"
	"strings"

	"google.golang.org/protobuf/proto"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
)

type Handler struct{ Service app.Service }

func (h Handler) Handle(ctx context.Context, env *events.EventEnvelope, msg proto.Message) error {
	v := app.Event{ID: env.EventId}
	switch e := msg.(type) {
	case *events.TripPlanAccepted:
		at := e.ReceivedAt.AsTime()
		v.Trip = e.TripId
		v.Changed = &at
		v.Visits = append(v.Visits, e.AddedVisitIds...)
		v.Visits = append(v.Visits, e.ChangedVisitIds...)
		v.Visits = append(v.Visits, e.RemovedVisitIds...)
	case *events.DecisionRecorded:
		v.Trip = e.TripId
		v.Visit = e.VisitId
		v.Situation = e.SituationId
		v.Decision = true
		v.Operation = e.OperationId
	case *events.TmsOperationStateChanged:
		v.Trip = e.TripId
		v.Visit = e.VisitId
		v.Situation = e.SituationId
		v.Operation = e.OperationId
		v.Kind = strings.ToLower(strings.TrimPrefix(e.Kind.String(), "OPERATION_KIND_"))
		v.State = strings.ToLower(strings.TrimPrefix(e.To.String(), "OPERATION_STATE_"))
	case interface {
		GetVisitId() string
		GetTripId() string
	}:
		v.Trip = e.GetTripId()
		v.Visit = e.GetVisitId()
	default:
		return nil
	}
	return h.Service.Rescore(ctx, v)
}

func (h Handler) Register(group *kafka.ConsumerGroup) {
	for _, name := range []string{"TripPlanAccepted", "VisitFactRecorded", "VisitPredictionAccepted", "VisitPredictionUnavailable", "DecisionRecorded", "TmsOperationStateChanged"} {
		group.Handle("idf.events.v1."+name, h.Handle)
	}
	group.Handle("idf.events.v1.TripSnapshotCreated", kafka.Ignore)
}
