package logger

import (
	"context"
	"io"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel/trace"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/buildinfo"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type key struct{}

func With(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, key{}, l)
}

func From(ctx context.Context) *slog.Logger {
	l, ok := ctx.Value(key{}).(*slog.Logger)
	if !ok {
		l = slog.New(slog.DiscardHandler)
	}
	if s := trace.SpanContextFromContext(ctx); s.IsValid() {
		return l.With("trace_id", s.TraceID().String(), "span_id", s.SpanID().String())
	}
	return l
}

func New(w io.Writer, level slog.Level, extra ...slog.Handler) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(safe{slog.NewMultiHandler(append([]slog.Handler{h}, extra...)...)}).With("service", "core", "version", buildinfo.Version)
}

type safe struct{ slog.Handler }

func redact(a slog.Attr) slog.Attr {
	for _, word := range []string{"password", "token", "key", "authorization", "dsn", "secret", "document", "answer", "prompt", "latitude", "longitude"} {
		if strings.Contains(strings.ToLower(a.Key), word) {
			return slog.String(a.Key, "***")
		}
	}
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup {
		items := a.Value.Group()
		clean := make([]slog.Attr, len(items))
		for i, v := range items {
			clean[i] = redact(v)
		}
		return slog.GroupAttrs(a.Key, clean...)
	}
	return a
}

func (s safe) WithAttrs(a []slog.Attr) slog.Handler {
	for i := range a {
		a[i] = redact(a[i])
	}
	return safe{s.Handler.WithAttrs(a)}
}
func (s safe) WithGroup(name string) slog.Handler { return safe{s.Handler.WithGroup(name)} }
func (s safe) Handle(ctx context.Context, r slog.Record) error {
	v := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	v.AddAttrs(slog.String("log.record.uid", xid.V7{}.New().String()))
	r.Attrs(func(a slog.Attr) bool { v.AddAttrs(redact(a)); return true })
	return s.Handler.Handle(ctx, v)
}
