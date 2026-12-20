package kafka

import (
	"context"

	"google.golang.org/protobuf/proto"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
)

type Slots interface {
	Confirm(context.Context, string, string, domain.Slot) error
}

func Handler(db Slots) func(context.Context, *events.EventEnvelope, proto.Message) error {
	return func(ctx context.Context, _ *events.EventEnvelope, msg proto.Message) error {
		event, ok := msg.(*events.TmsOperationStateChanged)
		if !ok || event.To.String() != "OPERATION_STATE_CONFIRMED" || event.Kind.String() != "OPERATION_KIND_RECEPTION_RESCHEDULE" {
			return nil
		}
		if event.ConfirmedSlotId == "" || !event.ConfirmedWindowStart.IsValid() || !event.ConfirmedWindowEnd.IsValid() || !event.ChangedAt.IsValid() || !event.ConfirmedWindowStart.AsTime().Before(event.ConfirmedWindowEnd.AsTime()) {
			logger.From(ctx).WarnContext(ctx, "Нет подтверждённого слота")
			return nil
		}
		return db.Confirm(ctx, event.TripId, event.VisitId, domain.Slot{External: event.ConfirmedSlotId, Operation: event.OperationId, Confirmed: event.ChangedAt.AsTime(), Window: domain.Window{Start: event.ConfirmedWindowStart.AsTime(), End: event.ConfirmedWindowEnd.AsTime()}})
	}
}
