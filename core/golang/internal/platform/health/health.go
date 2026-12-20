package health

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

type (
	Probe  func(context.Context) error
	result struct {
		Status  string `json:"status"`
		Latency int64  `json:"latency_ms"`
	}
)

type Health struct {
	Role    string
	Checks  map[string]Probe
	ready   atomic.Bool
	results atomic.Value
}

func (h *Health) Mount(r chi.Router) {
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Get("/readyz", h.readiness)
}

func (h *Health) readiness(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	checks, _ := h.results.Load().(map[string]result)
	status := "ready"
	if !h.ready.Load() || checks["postgres"].Status != "up" {
		status = "unavailable"
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	name, _ := os.Hostname()
	_ = json.NewEncoder(w).Encode(map[string]any{"role": h.Role, "instance": name, "status": status, "checks": checks})
}
func (h *Health) Stop() { h.ready.Store(false) }
func (h *Health) Run(ctx context.Context) error {
	_ = h.refresh(ctx)
	h.ready.Store(true)
	return runner.Every(ctx, 15*time.Second, h.refresh)
}

func (h *Health) refresh(ctx context.Context) error {
	checks := map[string]result{}
	for _, name := range []string{"postgres", "kafka", "s3", "prediction", "rag", "tms", "clickhouse", "otelcol_agent"} {
		p := h.Checks[name]
		if p == nil {
			checks[name] = result{Status: "disabled"}
			continue
		}
		c, cancel := context.WithTimeout(ctx, time.Second)
		start := clock.System{}.Now()
		e := p(c)
		cancel()
		status := "up"
		if e != nil {
			status = "down"
		}
		checks[name] = result{status, time.Since(start).Milliseconds()}
	}
	h.results.Store(checks)
	return nil
}
