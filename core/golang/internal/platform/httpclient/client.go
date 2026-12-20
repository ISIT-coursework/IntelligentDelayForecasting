package httpclient

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/buildinfo"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func Register(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "idf_http_client_requests_total", Help: "Исходящие запросы"}, []string{"target", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "idf_http_client_duration_seconds", Help: "Время до получения заголовков ответа", Buckets: []float64{.05, .1, .25, .5, 1, 2, 5, 10, 15, 30}}, []string{"target", "code"}),
	}
	reg.MustRegister(m.requests, m.duration)
	return m
}

type transport struct {
	base    http.RoundTripper
	target  string
	metrics *Metrics
}

func New(target string, timeout time.Duration, m *Metrics) *http.Client {
	return &http.Client{Timeout: timeout, Transport: transport{otelhttp.NewTransport(http.DefaultTransport), target, m}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := clock.System{}.Now()
	r := req.Clone(req.Context())
	r.Header.Set("User-Agent", "idf-core/"+buildinfo.Version)
	if r.Header.Get("X-Request-ID") == "" {
		id := authctx.ClientFrom(r.Context()).RequestID
		if id == "" {
			id = xid.V7{}.New().String()
		}
		r.Header.Set("X-Request-ID", id)
	}
	resp, err := t.base.RoundTrip(r)
	if t.metrics != nil {
		code := "error"
		if resp != nil {
			code = strconv.Itoa(resp.StatusCode)
		}
		t.metrics.requests.WithLabelValues(t.target, code).Inc()
		t.metrics.duration.WithLabelValues(t.target, code).Observe(time.Since(start).Seconds())
	}
	return resp, err
}
