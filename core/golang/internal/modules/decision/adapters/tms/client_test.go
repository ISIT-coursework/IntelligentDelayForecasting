package tms

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
)

type timeoutTransport struct{}

func (timeoutTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, context.DeadlineExceeded
}

func TestRetryTrace(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	prior := otel.GetTracerProvider()
	otel.SetTracerProvider(trace.NewTracerProvider(trace.WithSpanProcessor(rec)))
	defer otel.SetTracerProvider(prior)
	c := New("http://local.invalid", "sensitive", time.Second, nil)
	c.HTTP.Transport = timeoutTransport{}
	op := domain.Operation{Trace: "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01", ID: "operation", Request: "req", Payload: []byte("sensitive")}
	u := c.Call(t.Context(), op, false)
	if u.State != "unknown" {
		t.Fatal(u.State)
	}
	spans := rec.Ended()
	if len(spans) != 2 || spans[0].Name() != "tms.submit" || spans[0].Status().Code != codes.Error || len(spans[1].Links()) != 1 || spans[1].Links()[0].SpanContext.TraceID().String() != "0123456789abcdef0123456789abcdef" || spans[1].Parent().IsValid() {
		t.Fatal("неверная связь трассировок")
	}
	for _, s := range spans {
		for _, a := range s.Attributes() {
			if strings.Contains(a.Value.String(), "sensitive") {
				t.Fatal("в трассировке найдено тело запроса или токен")
			}
		}
	}
}
