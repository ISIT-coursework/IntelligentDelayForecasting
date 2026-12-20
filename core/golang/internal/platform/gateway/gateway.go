package gateway

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	swagger "github.com/swaggo/files/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	apiv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/api/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/openapi"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func cidrs(c config.Config, key string) ([]*net.IPNet, error) {
	list := []*net.IPNet{}
	for _, cidr := range c.Strings(key) {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, err
		}
		list = append(list, network)
	}
	return list, nil
}

func trusts(list []*net.IPNet, ip string) bool {
	parsed := net.ParseIP(ip)
	for _, n := range list {
		if parsed != nil && n.Contains(parsed) {
			return true
		}
	}
	return false
}

// clientIP — адрес клиента. X-Forwarded-For учитывается, только если запрос пришёл от доверенного прокси
// (http.trusted_proxies); цепочка читается справа налево до первого недоверенного адреса.
func clientIP(r *http.Request, proxies []*net.IPNet) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !trusts(proxies, ip) {
		return ip
	}
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if net.ParseIP(hop) == nil {
			break
		}
		ip = hop
		if !trusts(proxies, hop) {
			break
		}
	}
	return ip
}

func New(ctx context.Context, c config.Config, conn *grpc.ClientConn, router chi.Router) error {
	proxies, e := cidrs(c, "http.trusted_proxies")
	if e != nil {
		return e
	}
	trusted, e := cidrs(c, "tracing.trusted_parent_cidrs")
	if e != nil {
		return e
	}
	mux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.HTTPBodyMarshaler{Marshaler: &runtime.JSONPb{MarshalOptions: protojson.MarshalOptions{UseProtoNames: true}, UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: false}}}),
		runtime.WithIncomingHeaderMatcher(func(k string) (string, bool) {
			k = strings.ToLower(k)
			return k, k == "x-request-id" || k == "idempotency-key"
		}),
		runtime.WithOutgoingHeaderMatcher(func(k string) (string, bool) { return "X-Request-ID", k == "x-request-id" }),
		runtime.WithErrorHandler(errorHandler), runtime.WithRoutingErrorHandler(routeError), runtime.WithMetadata(func(ctx context.Context, r *http.Request) metadata.MD { return traceMetadata(ctx, r, proxies) }),
		runtime.WithForwardResponseOption(func(ctx context.Context, w http.ResponseWriter, _ proto.Message) error {
			md, _ := runtime.ServerMetadataFromContext(ctx)
			if h := md.HeaderMD.Get("content-disposition"); len(h) > 0 {
				w.Header().Set("Content-Disposition", h[0])
			}
			if h := md.HeaderMD.Get("x-http-code"); len(h) > 0 && h[0] == strconv.Itoa(http.StatusCreated) {
				w.WriteHeader(http.StatusCreated)
			}
			return nil
		}))
	if e = Register(ctx, mux, conn); e != nil {
		return e
	}
	router.Get("/openapi/idf.swagger.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(openapi.Spec)
	})
	if c.Bool("swagger.enabled") {
		router.Get("/swagger/swagger-initializer.js", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = io.WriteString(w, `window.onload=()=>SwaggerUIBundle({url:"/openapi/idf.swagger.json",dom_id:"#swagger-ui",validatorUrl:null})`)
		})
		router.Handle("/swagger/*", http.StripPrefix("/swagger/", http.FileServerFS(swagger.FS)))
	}
	router.Handle("/*", otelhttp.NewHandler(protect(c, mux), "HTTP", otelhttp.WithPublicEndpointFn(func(r *http.Request) bool {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		return !trusts(trusted, host)
	})))
	return nil
}

func traceMetadata(ctx context.Context, r *http.Request, proxies []*net.IPNet) metadata.MD {
	span := trace.SpanFromContext(ctx)
	if path, ok := runtime.HTTPPathPattern(ctx); ok {
		span.SetName(r.Method + " " + path)
		span.SetAttributes(attribute.String("http.route", path))
	}
	ip := clientIP(r, proxies)
	headers := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, headers)
	headers["idf-client-ip"] = ip
	headers["idf-user-agent"] = strings.Map(func(v rune) rune {
		if v < 32 || v > 126 {
			return -1
		}
		return v
	}, r.UserAgent())
	return metadata.New(headers)
}

func protect(c config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 255 {
			id = xid.V7{}.New().String()
		}
		r.Header.Set("X-Request-ID", id)
		w.Header().Set("X-Request-ID", id)
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("idf.request_id", id))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(c.Strings("http.cors.allowed_origins"), origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, Idempotency-Key, Grpc-Timeout")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, Content-Disposition")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		if r.Body != nil && r.Body != http.NoBody {
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, c.Int64("http.body_limit_bytes")))
			if e != nil {
				writeError(w, 413, &apiv1.APIError{Code: "payload_too_large", Message: "Слишком большой запрос"})
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
		}
		// Убираем шаблон chi /*, иначе otelhttp заменяет им точный маршрут grpc-gateway.
		r.Pattern = ""
		next.ServeHTTP(w, r)
	})
}
