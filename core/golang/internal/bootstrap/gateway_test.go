package bootstrap

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/identity/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/gateway"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/grpcserver"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

type fake struct {
	pb.UnimplementedAuthServiceServer
}

func (fake) Authenticate(context.Context, string) (authctx.Principal, error) {
	return authctx.Principal{Role: "tms_integration"}, nil
}

func (fake) Login(_ context.Context, r *pb.LoginRequest) (*pb.LoginResponse, error) {
	if r.Login == "conflict" {
		return nil, apperr.New(apperr.KindConflict, "plan_version_conflict", "Изменена версия").With(map[string]any{"current_plan_version": 5})
	}
	return &pb.LoginResponse{AccessToken: "test"}, nil
}

func TestGateway(t *testing.T) {
	ctx := t.Context()
	rec := tracetest.NewSpanRecorder()
	old, prop := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdk.NewTracerProvider(sdk.WithSpanProcessor(rec)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer otel.SetTracerProvider(old)
	defer otel.SetTextMapPropagator(prop)
	cfg, e := config.Load("../../configs/config.example.yaml")
	if e != nil {
		t.Fatal(e)
	}
	s, e := grpcserver.New(cfg, slog.New(slog.DiscardHandler), fake{}, prometheus.NewRegistry())
	if e != nil {
		t.Fatal(e)
	}
	trips := trip.New(cfg, nil)
	fc := forecast.New(cfg, nil, trips, nil)
	mon := monitoring.New(cfg, nil, trips, fc, trips.Server, fc.Server)
	reg := regulation.New(cfg, nil, trips.Store)
	reports, err := analytics.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	register(s, fake{}, trips, fc, mon, decision.New(cfg, nil, trips, mon, trips.Server, fc.Server, nil), reg, advisory.New(cfg, nil, trips, trips.Store, fc, mon, reg, nil), reports.Server)
	rules, e := grpcserver.Policies()
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for name, svc := range s.GetServiceInfo() {
		for _, m := range svc.Methods {
			n++
			if rules["/"+name+"/"+m.Name].Access == nil {
				t.Fatal(name, m.Name)
			}
		}
	}
	if n == 0 || n != len(rules) {
		t.Fatal(n, len(rules))
	}
	l := bufconn.Listen(1 << 20)
	group := runner.New(ctx)
	group.Go(func(context.Context) error { return s.Serve(l) })
	defer func() { s.Stop(); _ = group.Wait() }()
	conn, e := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = conn.Close() }()
	router := chi.NewRouter()
	if e = gateway.New(ctx, cfg, conn, router); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		method, path, body, token, want string
		status                          int
	}{
		{"GET", "me", "", "", "unauthenticated", 401},
		{"GET", "me", "", "Bearer key", "permission_denied", 403},
		{"POST", "login", `{"extra":1}`, "", "validation_failed", 400},
		{"POST", "login", "{}", "", "fields", 400},
		{"POST", "login", `{"login":"a","password":"b"}`, "", "access_token", 200},
		{"POST", "login", `{"login":"conflict","password":"b"}`, "", "current_plan_version", 409},
		{"GET", "missing", "", "", "route_not_found", 404},
		{"GET", "login", "", "", "method_not_allowed", 405},
	} {
		r := httptest.NewRequest(tc.method, "/v1/auth/"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", tc.token)
		r.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.status || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), tc.want) || w.Header().Get("X-Request-ID") == "" {
			t.Errorf("%s: %d %s", tc.want, w.Code, w.Body.String())
		}
	}

	var linked, child bool
	for _, span := range rec.Ended() {
		if span.SpanKind() == trace.SpanKindClient {
			t.Fatal("лишний клиентский спан")
		}
		if span.Name() == "POST /v1/auth/login" && len(span.Links()) == 1 && !span.Parent().IsValid() {
			linked = true
			for _, rpc := range rec.Ended() {
				if rpc.Name() == "idf.identity.v1.AuthService/Login" && rpc.Parent().SpanID() == span.SpanContext().SpanID() {
					child = true
				}
			}
		}
	}
	if !linked || !child {
		t.Fatal("цепочка HTTP и gRPC", linked, child)
	}
}
