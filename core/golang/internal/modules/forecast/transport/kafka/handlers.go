package kafka

import (
	"context"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Handler struct{ Service app.Service }

func (h Handler) Snapshot(ctx context.Context, _ *events.EventEnvelope, m proto.Message) error {
	return h.Service.OnSnapshot(ctx, m.(*events.TripSnapshotCreated).SnapshotId)
}

func (h Handler) Result(ctx context.Context, _ *events.EventEnvelope, m proto.Message) error {
	p := m.(*events.VisitPredictionProduced)
	return h.Service.Accept(ctx, domain.Result{Trip: p.TripId, Visit: p.VisitId, Request: p.RequestId, Snapshot: p.SnapshotId, Outcome: strings.ToLower(strings.TrimPrefix(p.Outcome.String(), "PREDICTION_OUTCOME_")), Probability: p.DelayProbability, Model: p.ModelVersion, SHA: p.ModelSha256, Produced: p.ProducedAt.AsTime(), Failure: p.ErrorCode})
}

type (
	Predict func(context.Context, []byte, time.Time) (float64, string, string, string)
	Bridge  struct {
		Predict Predict
		Sender  outbox.Producer
		Code    string
		Clock   clock.Clock
	}
)

func (b Bridge) Handle(ctx context.Context, env *events.EventEnvelope, m proto.Message) error {
	p := m.(*events.VisitPredictionRequested)
	body, e := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(p.Features)
	if e != nil {
		return e
	}
	ctx = authctx.WithClient(ctx, authctx.Client{RequestID: p.RequestId})
	prob, model, sha, code := b.Predict(ctx, body, p.ExpiresAt.AsTime())
	outcome := events.PredictionOutcome_PREDICTION_OUTCOME_SUCCEEDED
	if code == "model_rejected_input" {
		outcome = events.PredictionOutcome_PREDICTION_OUTCOME_INVALID_INPUT
	} else if code != "" {
		outcome = events.PredictionOutcome_PREDICTION_OUTCOME_FAILED
	}
	now := b.Clock.Now()
	payload, e := anypb.New(&events.VisitPredictionProduced{RequestId: p.RequestId, VisitId: p.VisitId, TripId: p.TripId, SnapshotId: p.SnapshotId, Outcome: outcome, DelayProbability: prob, ModelVersion: model, ModelSha256: sha, EventCode: b.Code, ErrorCode: code, ProducedAt: timestamppb.New(now)})
	if e != nil {
		return e
	}
	result := &events.EventEnvelope{EventId: xid.V7{}.New().String(), EventType: string(payload.MessageName()), OccurredAt: timestamppb.New(now), Payload: payload, Producer: "core", AggregateType: "visit", AggregateId: p.VisitId, CorrelationId: env.CorrelationId, CausationId: env.EventId}
	data, e := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(result)
	if e != nil {
		return e
	}
	return b.Sender.Send(ctx, outbox.Message{Topic: "idf.forecast.prediction-results.v1", Key: p.VisitId, Value: data, Headers: map[string]string{"x-event-id": result.EventId, "x-event-type": result.EventType, "x-correlation-id": result.CorrelationId, "content-type": "application/json"}})
}

func (h Handler) Register(group *kafka.ConsumerGroup) {
	group.Handle("idf.events.v1.TripSnapshotCreated", h.Snapshot)
	group.Handle("idf.events.v1.TripPlanAccepted", kafka.Ignore)
	group.Handle("idf.events.v1.VisitFactRecorded", kafka.Ignore)
	group.Handle("idf.events.v1.VisitPredictionProduced", h.Result)
}
