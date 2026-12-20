package bootstrap

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/gateway"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/health"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

func serveHTTP(g *runner.Group, addr string, h http.Handler, c config.Config) error {
	l, e := new(net.ListenConfig).Listen(context.Background(), "tcp", addr)
	if e != nil {
		return e
	}
	s := &http.Server{Handler: h, ReadHeaderTimeout: c.Duration("http.read_header_timeout"), ReadTimeout: c.Duration("http.read_timeout"), WriteTimeout: c.Duration("http.write_timeout"), IdleTimeout: c.Duration("http.idle_timeout")}
	g.Go(func(context.Context) error {
		err := s.Serve(l)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	})
	g.Go(func(ctx context.Context) error {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), c.Duration("shutdown.timeout"))
		defer cancel()
		if err := s.Shutdown(stop); err != nil {
			return errors.Join(err, s.Close())
		}
		return nil
	})
	return nil
}

func api(ctx context.Context, g *runner.Group, c config.Config, s *grpc.Server, h *health.Health) error {
	r := chi.NewRouter()
	h.Mount(r)
	if s != nil {
		l, e := new(net.ListenConfig).Listen(ctx, "tcp", c.String("grpc.addr"))
		if e != nil {
			return e
		}
		local := bufconn.Listen(1 << 20)
		for _, listener := range []net.Listener{l, local} {
			g.Go(func(context.Context) error {
				err := s.Serve(listener)
				if errors.Is(err, grpc.ErrServerStopped) {
					return nil
				}
				return err
			})
		}
		g.Go(func(ctx context.Context) error {
			<-ctx.Done()
			timer := time.AfterFunc(c.Duration("shutdown.timeout"), s.Stop)
			defer timer.Stop()
			s.GracefulStop()
			return nil
		})
		conn, e := grpc.NewClient("passthrough:///core", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return local.DialContext(ctx) }), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(c.Int("grpc.max_recv_bytes"))))
		if e != nil {
			return e
		}
		g.Go(func(ctx context.Context) error { <-ctx.Done(); return conn.Close() })
		if e = gateway.New(ctx, c, conn, r); e != nil {
			return e
		}
	}
	if c.Bool("http.enabled") {
		return serveHTTP(g, c.String("http.addr"), r, c)
	}
	return nil
}
