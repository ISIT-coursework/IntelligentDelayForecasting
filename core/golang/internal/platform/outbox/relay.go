package outbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tracing"
)

type Message struct {
	ID, Topic, Key string
	Value          []byte
	Headers        map[string]string
	Created        time.Time
}
type Producer interface {
	Send(context.Context, Message) error
}
type Relay struct {
	Pool           *pgxpool.Pool
	Producer       Producer
	ContinueWithin time.Duration
}

func (r Relay) Run(ctx context.Context) error {
	return runner.Every(ctx, 200*time.Millisecond, r.Flush)
}

func (r Relay) Flush(ctx context.Context) error {
	t, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer func() { _ = t.Rollback(ctx) }()
	var locked bool
	if e = t.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('idf.outbox_relay'))").Scan(&locked); e != nil || !locked {
		return e
	}
	// До подтверждения первой записи ключа последующие записи остаются в очереди.
	rows, e := t.Query(ctx, `SELECT id::text,topic,message_key,envelope,headers,created_at FROM outbox_messages m
WHERE published_at IS NULL AND next_attempt_at<=now() AND NOT EXISTS(
 SELECT 1 FROM outbox_messages prev WHERE prev.topic=m.topic AND prev.message_key=m.message_key
 AND prev.published_at IS NULL AND (prev.created_at,prev.id)<(m.created_at,m.id))
ORDER BY created_at,id LIMIT 200 FOR UPDATE SKIP LOCKED`)
	if e != nil {
		return e
	}
	batch, e := pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
	if e != nil {
		return e
	}
	for _, m := range batch {
		age := time.Since(m.Created)
		send, span := tracing.Async(ctx, "publish "+m.Topic, trace.SpanKindProducer, m.Headers, age, r.ContinueWithin)
		span.SetAttributes(attribute.String("messaging.system", "kafka"), attribute.String("messaging.destination.name", m.Topic), attribute.String("messaging.message.id", m.ID), attribute.String("idf.event_type", m.Headers["x-event-type"]), attribute.Int64("idf.outbox.age_ms", age.Milliseconds()))
		err := r.Producer.Send(send, m)
		if err != nil {
			span.SetStatus(codes.Error, "Kafka")
		}
		span.End()
		if err == nil {
			_, e = t.Exec(ctx, "UPDATE outbox_messages SET published_at=now(), last_error=NULL WHERE id=$1", m.ID)
		} else {
			_, e = t.Exec(ctx, `UPDATE outbox_messages SET last_error='Kafka недоступна',attempts=attempts+1,
next_attempt_at=now()+make_interval(secs=>(ARRAY[1,2,5,15,60])[least(attempts+1,5)]) WHERE id=$1`, m.ID)
		}
		if e != nil {
			return e
		}
	}
	return t.Commit(ctx)
}

func (r Relay) Cleanup(ctx context.Context) error {
	_, e := r.Pool.Exec(ctx, "DELETE FROM outbox_messages WHERE published_at < now()-interval '7 days'; DELETE FROM inbox_messages WHERE processed_at < now()-interval '30 days'")
	return e
}
