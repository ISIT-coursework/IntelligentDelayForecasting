package tracing

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	logs "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/buildinfo"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

type Provider struct {
	traces   *sdk.TracerProvider
	logs     *logs.LoggerProvider
	Handlers []slog.Handler
}

func (p *Provider) Close(ctx context.Context) error {
	var err error
	if p.logs != nil {
		err = p.logs.Shutdown(ctx)
	}
	if p.traces != nil {
		err = errors.Join(err, p.traces.Shutdown(ctx))
	}
	return err
}

func Start(ctx context.Context, c config.Config) (*Provider, error) {
	p := &Provider{}
	if !c.Bool("tracing.enabled") {
		return p, nil
	}
	host, e := os.Hostname()
	if e != nil {
		return nil, e
	}
	res := resource.NewSchemaless(attribute.String("service.name", "core"), attribute.String("service.version", buildinfo.Version), attribute.String("service.instance.id", host), attribute.String("deployment.environment.name", c.String("app.env")), attribute.String("idf.build.commit", buildinfo.Commit))
	end := c.String("tracing.endpoint")
	to := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(end)}
	lo := []otlploggrpc.Option{otlploggrpc.WithEndpoint(end)}
	if c.Bool("tracing.insecure") {
		to = append(to, otlptracegrpc.WithInsecure())
		lo = append(lo, otlploggrpc.WithInsecure())
	}
	exp, e := otlptracegrpc.New(ctx, to...)
	if e != nil {
		return nil, e
	}
	sampler := sdk.AlwaysSample()
	if c.String("tracing.sampler.type") == "parentbased_traceidratio" {
		sampler = sdk.TraceIDRatioBased(c.Float64("tracing.sampler.ratio"))
	}
	p.traces = sdk.NewTracerProvider(sdk.WithResource(res), sdk.WithSampler(sdk.ParentBased(sampler)), sdk.WithBatcher(exp, sdk.WithMaxQueueSize(c.Int("tracing.batch.max_queue")), sdk.WithMaxExportBatchSize(c.Int("tracing.batch.max_export_batch")), sdk.WithBatchTimeout(c.Duration("tracing.batch.timeout"))))
	otel.SetTracerProvider(p.traces)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if c.Bool("tracing.logs_enabled") {
		out, err := otlploggrpc.New(ctx, lo...)
		if err != nil {
			return nil, errors.Join(err, p.Close(ctx))
		}
		p.logs = logs.NewLoggerProvider(logs.WithResource(res), logs.WithProcessor(logs.NewBatchProcessor(out)))
		p.Handlers = []slog.Handler{otelslog.NewHandler("core", otelslog.WithLoggerProvider(p.logs))}
	}
	return p, nil
}

func Async(ctx context.Context, name string, kind trace.SpanKind, headers map[string]string, age, limit time.Duration) (context.Context, trace.Span) {
	parent := propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier(headers))
	opts := []trace.SpanStartOption{trace.WithSpanKind(kind)}
	if sc := trace.SpanContextFromContext(parent); sc.IsValid() && age > limit {
		opts = append(opts, trace.WithNewRoot(), trace.WithLinks(trace.Link{SpanContext: sc}), trace.WithAttributes(attribute.String("idf.link.reason", "async_delay")))
	}
	return otel.Tracer("core").Start(parent, name, opts...)
}
