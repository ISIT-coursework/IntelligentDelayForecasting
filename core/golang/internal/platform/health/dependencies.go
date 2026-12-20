package health

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

func (h *Health) Dependencies(c config.Config) {
	if c.String("forecast.mode") == "http_bridge" {
		h.Checks["prediction"] = probe(c.String("forecast.bridge.base_url") + "/health")
	}
	h.Checks["rag"] = probe(c.String("advisory.rag_base_url") + "/health")
	if host, _, e := net.SplitHostPort(c.String("tracing.endpoint")); e == nil && c.Bool("tracing.enabled") {
		h.Checks["otelcol_agent"] = probe("http://" + net.JoinHostPort(host, "13133") + "/")
	}
	if base := c.String("decision.tms.base_url"); base != "" {
		h.Checks["tms"] = probe(strings.TrimRight(base, "/") + "/health")
	}
}

func probe(url string) Probe {
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context) error {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if e != nil {
			return e
		}
		r, e := client.Do(req)
		if e != nil {
			return e
		}
		if e = r.Body.Close(); e != nil {
			return e
		}
		if r.StatusCode != http.StatusOK {
			return errors.New("сервис не готов")
		}
		return nil
	}
}
