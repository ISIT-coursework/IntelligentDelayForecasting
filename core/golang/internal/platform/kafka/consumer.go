package kafka

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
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

// Run обрабатывает записи до отмены ctx или закрытия клиента. Временные сбои Kafka и PostgreSQL
// не останавливают процесс: запись обрабатывается и подтверждается повторно с задержкой (D-28).
func (g *ConsumerGroup) Run(ctx context.Context) error {
	defer g.AllowRebalance()
	for ctx.Err() == nil {
		batch := g.PollRecords(ctx, 1)
		if ctx.Err() != nil {
			return nil
		}
		var fatal error
		failed := false
		batch.EachError(func(_ string, _ int32, err error) {
			if errors.Is(err, kgo.ErrClientClosed) {
				fatal = err
				return
			}
			failed = true
			logger.From(ctx).WarnContext(ctx, "Сбой чтения Kafka, повтор", "consumer", g.group, "error_type", fmt.Sprintf("%T", err))
		})
		if fatal != nil {
			return fatal
		}
		records := batch.Records()
		if failed && len(records) == 0 && !g.sleep(ctx, 0) {
			return nil
		}
		for _, r := range records {
			if !g.retry(ctx, "process", func() error { return g.process(ctx, r) }) ||
				!g.retry(ctx, "commit", func() error { return g.CommitRecords(ctx, r) }) {
				return nil
			}
		}
		g.AllowRebalance()
	}
	return nil
}

// retry повторяет шаг до успеха; false — ctx отменён или клиент закрыт.
func (g *ConsumerGroup) retry(ctx context.Context, step string, fn func() error) bool {
	for i := 0; ; i++ {
		err := fn()
		if err == nil {
			return true
		}
		if ctx.Err() != nil || errors.Is(err, kgo.ErrClientClosed) {
			return false
		}
		logger.From(ctx).WarnContext(ctx, "Сбой потребителя Kafka, повтор", "consumer", g.group, "step", step, "attempt", i+1, "error_type", fmt.Sprintf("%T", err))
		if !g.sleep(ctx, i) {
			return false
		}
	}
}

func (g *ConsumerGroup) sleep(ctx context.Context, attempt int) bool {
	d := time.Second
	if len(g.backoff) > 0 {
		d = g.backoff[min(attempt, len(g.backoff)-1)]
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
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
				if !g.sleep(ctx, i) {
					return ctx.Err()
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
