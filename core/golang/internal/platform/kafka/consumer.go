package kafka

import (
	"context"
	"errors"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/inbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tracing"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type (
	Handler       func(context.Context, *events.EventEnvelope, proto.Message) error
	ConsumerGroup struct {
		*Client
		OnDLQ    func(string)
		group    string
		manager  tx.Manager
		handlers map[string]Handler
		limit    time.Duration
		retries  int
		backoff  []time.Duration
	}
)

func Consumer(cfg config.Config, manager tx.Manager, group, topic string) (*ConsumerGroup, error) {
	c, e := New(cfg, kgo.ConsumerGroup(group), kgo.ConsumeTopics(topic), kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(), kgo.SessionTimeout(cfg.Duration("kafka.consumer.session_timeout")))
	if e != nil {
		return nil, e
	}
	g := &ConsumerGroup{Client: c, group: group, manager: manager, handlers: map[string]Handler{}, limit: cfg.Duration("tracing.continue_within"), retries: cfg.Int("kafka.consumer.max_retries_before_dlq")}
	for _, s := range cfg.Strings("kafka.consumer.retry_backoff") {
		d, err := time.ParseDuration(s)
		if err != nil {
			c.Close()
			return nil, err
		}
		g.backoff = append(g.backoff, d)
	}
	return g, nil
}
func (g *ConsumerGroup) Handle(eventType string, h Handler) { g.handlers[eventType] = h }
func (g *ConsumerGroup) Run(ctx context.Context) error {
	defer g.AllowRebalance()
	for ctx.Err() == nil {
		batch := g.PollRecords(ctx, 1)
		if ctx.Err() != nil {
			return nil
		}
		if err := batch.Err(); err != nil {
			return err
		}
		for _, r := range batch.Records() {
			if e := g.process(ctx, r); e != nil {
				return e
			}
			if e := g.CommitRecords(ctx, r); e != nil {
				return e
			}
		}
		g.AllowRebalance()
	}
	return nil
}

func (g *ConsumerGroup) process(ctx context.Context, r *kgo.Record) error {
	headers := map[string]string{}
	for _, h := range r.Headers {
		headers[h.Key] = string(h.Value)
	}
	ctx, span := tracing.Async(ctx, "process "+r.Topic, trace.SpanKindConsumer, headers, time.Since(r.Timestamp), g.limit)
	defer span.End()
	span.SetAttributes(attribute.String("messaging.consumer.group.name", g.group), attribute.String("messaging.destination.name", r.Topic))
	env := new(events.EventEnvelope)
	decode := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(r.Value, env)
	id, err := xid.Parse(env.EventId)
	h := g.handlers[env.EventType]
	reason := "invalid_envelope"
	if decode == nil && err == nil && h != nil && env.Payload != nil && string(env.Payload.MessageName()) == env.EventType && env.OccurredAt.IsValid() {
		msg, e := env.Payload.UnmarshalNew()
		if e == nil {
			span.SetAttributes(attribute.String("messaging.message.id", env.EventId), attribute.String("idf.event_type", env.EventType))
			for i := 0; ; i++ {
				// Мост ML не меняет БД. Офсет подтверждается только после публикации результата.
				if g.manager == nil {
					e = h(ctx, env, msg)
				} else {
					e = g.manager.WithinTx(ctx, func(ctx context.Context) error {
						ok, claimErr := inbox.Claim(ctx, g.group, id)
						if claimErr != nil {
							return claimErr
						}
						span.SetAttributes(attribute.Bool("idf.inbox.duplicate", !ok))
						if !ok {
							return nil
						}
						return h(ctx, env, msg)
					})
				}
				if e == nil {
					return nil
				}
				if errors.Is(e, context.Canceled) || ctx.Err() != nil {
					return e
				}
				if i >= g.retries {
					reason = "retries_exhausted"
					break
				}
				d := time.Second
				if len(g.backoff) > 0 {
					d = g.backoff[min(i, len(g.backoff)-1)]
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(d):
				}
			}
		}
	}
	span.SetStatus(codes.Error, reason)
	dlq := &kgo.Record{Topic: r.Topic + ".dlq", Key: r.Key, Value: r.Value, Headers: append(r.Headers, kgo.RecordHeader{Key: "x-error", Value: []byte(reason)}, kgo.RecordHeader{Key: "x-consumer", Value: []byte(g.group)})}
	err = g.ProduceSync(ctx, dlq).FirstErr()
	if err == nil && g.OnDLQ != nil {
		g.OnDLQ(r.Topic)
	}
	return err
}
func Ignore(context.Context, *events.EventEnvelope, proto.Message) error { return nil }
