package tms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
)

type Client struct {
	Base, Key string
	HTTP      *http.Client
}

func New(base, key string, d time.Duration, m *httpclient.Metrics) Client {
	return Client{base, key, httpclient.New("tms", d, m)}
}

type reply struct {
	ID       string `json:"request_id"`
	External string `json:"external_operation_id"`
	Status   string `json:"status"`
	Reason   string `json:"reason_code"`
	Code     string `json:"code"`
	Class    string `json:"error_class"`
	Slot     *struct {
		ID     string `json:"external_slot_id"`
		Window struct{ Start, End *time.Time }
	}
}

func (c Client) Call(ctx context.Context, o domain.Operation, lookup bool) (result domain.Update) {
	name, path, method := "tms.submit", "/v1/plan-change-requests", http.MethodPost
	if o.Kind == "reception_reschedule" {
		path = "/v1/reception-reschedule-requests"
	}
	var body io.Reader = bytes.NewReader(o.Payload)
	if lookup {
		name = "tms.lookup"
		path = "/v1/operations/by-request/" + o.Request
		method = http.MethodGet
		body = nil
	}
	if !trace.SpanContextFromContext(ctx).IsValid() {
		reason := "retry"
		if lookup {
			reason = "reconcile"
		}
		parent := propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": o.Trace})
		opts := []trace.SpanStartOption{trace.WithNewRoot(), trace.WithAttributes(attribute.Bool("idf.critical", true), attribute.String("idf.correlation_id", o.Situation), attribute.String("idf.link.reason", reason))}
		if sc := trace.SpanContextFromContext(parent); sc.IsValid() {
			opts = append(opts, trace.WithLinks(trace.Link{SpanContext: sc}))
		}
		var job trace.Span
		ctx, job = otel.Tracer("core").Start(ctx, "job tms."+reason, opts...)
		defer job.End()
	}
	ctx, span := otel.Tracer("core").Start(ctx, name, trace.WithAttributes(attribute.Bool("idf.critical", true), attribute.String("idf.correlation_id", o.Situation)))
	defer span.End()
	defer func() {
		span.SetAttributes(attribute.String("idf.operation_id", o.ID), attribute.String("idf.tms.outcome", result.State))
		if result.State == "unknown" || result.State == "" {
			span.SetStatus(codes.Error, "Нет достоверного ответа ТМС")
		}
	}()
	fallback := domain.Update{State: "unknown", Reason: "unknown_outcome"}
	if lookup {
		fallback = domain.Update{Reason: "dependency_unavailable"}
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if e != nil {
		return fallback
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("X-Request-ID", o.Request)
	if !lookup {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", o.Key)
		// Убираем автоматический повтор POST на переиспользованном соединении.
		req.GetBody = nil
	}
	r, e := c.HTTP.Do(req)
	if e != nil {
		var op *net.OpError
		if !lookup && errors.As(e, &op) && op.Op == "dial" {
			return domain.Update{State: "prepared", Reason: "not_delivered"}
		}
		return fallback
	}
	defer func() { _ = r.Body.Close() }()
	if lookup && r.StatusCode == http.StatusNotFound {
		return domain.Update{State: "prepared", Reason: "not_found"}
	}
	var v reply
	b, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if e != nil || json.Unmarshal(b, &v) != nil || v.ID != "" && v.ID != o.Request {
		return fallback
	}
	if !lookup {
		switch r.StatusCode {
		case http.StatusServiceUnavailable:
			if v.Class == "temporarily_unavailable" {
				return domain.Update{State: "prepared", Reason: v.Code}
			}
		case http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusConflict:
			if v.Class == "invalid_input" || v.Class == "operation_refused" {
				return domain.Update{State: "rejected", Reason: v.Code}
			}
		}
	}
	if v.ID != o.Request || r.StatusCode != http.StatusOK && (lookup || r.StatusCode != http.StatusAccepted) {
		return fallback
	}
	if r.StatusCode == http.StatusAccepted && v.Status != "accepted" && v.Status != "in_progress" {
		return fallback
	}
	u := domain.Update{State: v.Status, External: v.External, Reason: v.Reason}
	switch v.Status {
	case "accepted", "rejected":
	case "in_progress":
		u.State = "pending"
	case "confirmed":
		if v.Slot != nil {
			u.Slot = v.Slot.ID
			u.Start = v.Slot.Window.Start
			u.End = v.Slot.Window.End
		}
		if o.Kind == "reception_reschedule" && !u.ValidSlot() {
			return domain.Update{State: "unknown", Reason: "confirmation_without_slot"}
		}
	default:
		return fallback
	}
	return u
}
