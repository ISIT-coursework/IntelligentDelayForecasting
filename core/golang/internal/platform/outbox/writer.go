package outbox

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Meta struct {
	AggregateType              string
	AggregateID                xid.ID
	AggregateVersion           int64
	CorrelationID, CausationID string
}
type Writer struct {
	Clock clock.Clock
	IDs   xid.Generator
}

func (w Writer) Add(ctx context.Context, topic, key string, payload proto.Message, meta Meta) error {
	t, ok := postgres.Transaction(ctx)
	if !ok {
		return errors.New("outbox требует транзакцию")
	}
	v, e := anypb.New(payload)
	if e != nil {
		return e
	}
	now := w.Clock.Now()
	env := &events.EventEnvelope{EventId: w.IDs.New().String(), EventType: string(v.MessageName()), OccurredAt: timestamppb.New(now), Payload: v, Producer: "core", AggregateType: meta.AggregateType, AggregateId: meta.AggregateID.String(), AggregateVersion: meta.AggregateVersion, CorrelationId: meta.CorrelationID, CausationId: meta.CausationID}
	b, e := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(env)
	if e != nil {
		return e
	}
	headers := propagation.MapCarrier{"x-event-id": env.EventId, "x-event-type": env.EventType, "content-type": "application/json", "x-correlation-id": env.CorrelationId}
	propagation.TraceContext{}.Inject(ctx, headers)
	_, e = t.Exec(ctx, `INSERT INTO outbox_messages(id,topic,message_key,event_type,envelope,headers,created_at,next_attempt_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, env.EventId, topic, key, env.EventType, b, headers, now)
	return e
}
