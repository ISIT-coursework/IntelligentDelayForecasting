package grpcserver

import (
	"context"
	"log/slog"
	"net"
	"runtime/debug"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Server struct {
	rules    Registry
	auth     Authenticator
	cfg      config.Config
	log      *slog.Logger
	count    *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func New(c config.Config, l *slog.Logger, a Authenticator, r prometheus.Registerer) (*grpc.Server, error) {
	rules, e := Policies()
	if e != nil {
		return nil, e
	}
	s := &Server{rules: rules, cfg: c, log: l, auth: a, count: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "idf_grpc_requests_total", Help: "Вызовы gRPC"}, []string{"method", "code"}), duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "idf_grpc_request_duration_seconds", Help: "Длительность gRPC"}, []string{"method"})}
	for _, m := range []prometheus.Collector{s.count, s.duration} {
		if e = r.Register(m); e != nil {
			return nil, e
		}
	}
	return grpc.NewServer(grpc.MaxRecvMsgSize(c.Int("grpc.max_recv_bytes")), grpc.StatsHandler(otelgrpc.NewServerHandler()), grpc.ChainUnaryInterceptor(s.observe, s.deadline, s.authorize, validate, principal)), nil
}

func principal(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	if p, ok := authctx.From(ctx); ok {
		trace.SpanFromContext(ctx).SetAttributes(attribute.String("idf.principal.role", p.Role))
		ctx = logger.With(ctx, logger.From(ctx).With("principal_id", p.ID.String()))
	}
	return next(ctx, req)
}

func (s *Server) deadline(ctx context.Context, req any, i *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	d := s.cfg.Duration("http.request_timeouts." + i.FullMethod)
	if d == 0 {
		d = s.cfg.Duration("http.request_timeouts.default")
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return next(ctx, req)
}

func (s *Server) observe(ctx context.Context, req any, i *grpc.UnaryServerInfo, next grpc.UnaryHandler) (resp any, err error) {
	start := clock.System{}.Now()
	method := i.FullMethod
	get := func(k string) string {
		v := metadata.ValueFromIncomingContext(ctx, k)
		if len(v) > 0 {
			return v[0]
		}
		return ""
	}
	id := get("x-request-id")
	if id == "" || len(id) > 255 {
		id = xid.V7{}.New().String()
	}
	if e := grpc.SetTrailer(ctx, metadata.Pairs("x-request-id", id)); e != nil {
		return nil, status.Error(codes.Internal, "Внутренняя ошибка")
	}
	client := authctx.Client{RequestID: id, Agent: get("user-agent")}
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		client.IP, _, _ = net.SplitHostPort(p.Addr.String())
		if p.Addr.Network() == "bufconn" {
			client.IP = get("idf-client-ip")
			client.Agent = get("idf-user-agent")
		}
	}
	ctx = authctx.WithClient(ctx, client)
	ctx = logger.With(ctx, s.log.With("rpc", method, "request_id", id))
	rule := s.rules[method].Trace
	slow := rule.GetSlowThreshold().AsDuration()
	if slow == 0 {
		slow = s.cfg.Duration("tracing.default_slow_threshold")
	}
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attribute.Bool("idf.critical", rule.GetCritical()), attribute.String("idf.request_id", id))
	defer func() {
		if recover() != nil {
			logger.From(ctx).ErrorContext(ctx, "Паника обработчика", "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "Внутренняя ошибка")
		}
		elapsed := time.Since(start)
		code := status.Code(err).String()
		s.count.WithLabelValues(method, code).Inc()
		s.duration.WithLabelValues(method).Observe(elapsed.Seconds())
		span.SetAttributes(attribute.Bool("idf.slow", elapsed >= slow))
		if err != nil {
			reason := strings.ToLower(code)
			for _, v := range status.Convert(err).Details() {
				if info, ok := v.(*errdetails.ErrorInfo); ok {
					reason = info.Reason
				}
			}
			span.SetAttributes(attribute.String("idf.error.code", reason))
		}
		logger.From(ctx).InfoContext(ctx, "Вызов gRPC", "code", code, "duration_ms", elapsed.Milliseconds())
	}()
	return next(ctx, req)
}
