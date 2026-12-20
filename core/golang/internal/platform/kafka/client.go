package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"
	"go.opentelemetry.io/otel/propagation"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
)

type Client struct{ *kgo.Client }

func New(c config.Config, opts ...kgo.Opt) (*Client, error) {
	options := []kgo.Opt{kgo.SeedBrokers(c.Strings("kafka.brokers")...), kgo.ClientID(c.String("kafka.client_id")), kgo.RequiredAcks(kgo.AllISRAcks()), kgo.RecordDeliveryTimeout(10 * time.Second)}
	user, pass := c.String("kafka.sasl.username"), c.String("kafka.sasl.password")
	a := scram.Auth{User: user, Pass: pass}
	switch c.String("kafka.sasl.mechanism") {
	case "":
	case "PLAIN":
		options = append(options, kgo.SASL(plain.Auth{User: user, Pass: pass}.AsMechanism()))
	case "SCRAM-SHA-256":
		options = append(options, kgo.SASL(a.AsSha256Mechanism()))
	case "SCRAM-SHA-512":
		options = append(options, kgo.SASL(a.AsSha512Mechanism()))
	default:
		return nil, fmt.Errorf("неизвестный механизм Kafka SASL")
	}
	client, e := kgo.NewClient(append(options, opts...)...)
	if e != nil {
		return nil, e
	}
	return &Client{client}, nil
}

func (c *Client) Send(ctx context.Context, m outbox.Message) error {
	r := &kgo.Record{Topic: m.Topic, Key: []byte(m.Key), Value: m.Value}
	propagation.TraceContext{}.Inject(ctx, propagation.MapCarrier(m.Headers))
	for k, v := range m.Headers {
		r.Headers = append(r.Headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}
	return c.ProduceSync(ctx, r).FirstErr()
}
