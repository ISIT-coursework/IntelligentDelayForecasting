package mlhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
)

type Client struct {
	Base     string
	HTTP     *http.Client
	Attempts int
	Clock    clock.Clock
	mu       sync.Mutex
	sha      string
	until    time.Time
}

func New(base string, timeout time.Duration, attempts int, m *httpclient.Metrics) *Client {
	return &Client{Base: base, Attempts: attempts, Clock: clock.System{}, HTTP: httpclient.New("prediction", timeout, m)}
}

type Response struct {
	Probability *float64 `json:"delay_probability"`
	Model       string   `json:"model_version"`
	SHA         string   `json:"model_sha256"`
}

func (c *Client) request(ctx context.Context, path string, b []byte) (Response, int) {
	method := http.MethodPost
	if b == nil {
		method = http.MethodGet
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(b))
	if e != nil {
		return Response{}, 0
	}
	req.Header.Set("Content-Type", "application/json")
	r, e := c.HTTP.Do(req)
	if e != nil {
		return Response{}, 0
	}
	defer func() { _ = r.Body.Close() }()
	var out Response
	if r.StatusCode == http.StatusOK {
		if e = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&out); e != nil {
			return Response{}, 0
		}
	}
	return out, r.StatusCode
}

func (c *Client) modelHash(ctx context.Context) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Clock.Now().Before(c.until) {
		return c.sha
	}
	r, n := c.request(ctx, "/health", nil)
	if n != 200 {
		return ""
	}
	c.sha = r.SHA
	c.until = c.Clock.Now().Add(5 * time.Minute)
	return c.sha
}

func (c *Client) Predict(ctx context.Context, b []byte, expires time.Time) (Response, string) {
	ctx, span := otel.Tracer("core").Start(ctx, "forecast.bridge.predict")
	defer span.End()
	ctx, cancel := context.WithDeadline(ctx, expires)
	defer cancel()
	for i := 0; i < c.Attempts; i++ {
		if !c.Clock.Now().Before(expires) {
			return Response{}, "request_expired"
		}
		r, n := c.request(ctx, "/v1/predict", b)
		if n == 200 && r.Probability != nil {
			r.SHA = c.modelHash(ctx)
			return r, ""
		}
		if n == 422 {
			return Response{}, "model_rejected_input"
		}
		if n >= 400 && n < 500 || ctx.Err() != nil {
			break
		}
	}
	span.SetStatus(codes.Error, "prediction_service_unavailable")
	return Response{}, "prediction_service_unavailable"
}
