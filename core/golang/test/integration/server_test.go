//go:build integration || e2e

package integration

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/bootstrap"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

func address(t *testing.T) string {
	l, e := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check(t, e)
	defer l.Close()
	return l.Addr().String()
}

func request(t *testing.T, url, body, token string) (int, string, error) {
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	r, e := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	check(t, e)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 4 * time.Second}
	resp, e := client.Do(r)
	if e != nil {
		return 0, "", e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), e
}

func launch(t *testing.T, c config.Config, role string) string {
	for _, k := range []string{"http.addr", "grpc.addr", "metrics.addr"} {
		check(t, c.Set(k, address(t)))
	}
	if c.String("kafka.client_id") != "integration" {
		check(t, c.Set("kafka.brokers", []string{}))
	}
	ctx, cancel := context.WithCancel(t.Context())
	g := runner.New(ctx)
	g.Go(func(ctx context.Context) error { return bootstrap.Run(ctx, c, role) })
	t.Cleanup(func() {
		start := clock.System{}.Now()
		cancel()
		check(t, g.Wait())
		if time.Since(start) > c.Duration("shutdown.timeout") {
			t.Fatal("долгая остановка")
		}
	})
	url := "http://" + c.String("http.addr")
	for range 100 {
		if n, _, e := request(t, url+"/readyz", "", ""); e == nil && n == 200 {
			return url
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("не запустился")
	return ""
}

func TestRoles(t *testing.T) {
	c, _ := database(t)
	for _, role := range []string{"api", "worker", "all"} {
		t.Run(role, func(t *testing.T) {
			url := launch(t, c, role)
			n, _, e := request(t, url+"/v1/auth/me", "", "")
			check(t, e)
			want := 401
			if role == "worker" {
				want = 404
			}
			if n != want {
				t.Fatal(n)
			}
		})
	}
}
