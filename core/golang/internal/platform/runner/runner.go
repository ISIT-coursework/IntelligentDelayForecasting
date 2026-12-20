package runner

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"
)

type Group struct {
	ctx   context.Context
	group *errgroup.Group
}

func New(ctx context.Context) *Group               { g, c := errgroup.WithContext(ctx); return &Group{c, g} }
func (g *Group) Go(fn func(context.Context) error) { g.group.Go(func() error { return fn(g.ctx) }) }
func (g *Group) Wait() error                       { return g.group.Wait() }
func Every(ctx context.Context, period time.Duration, fn func(context.Context) error) error {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := fn(ctx); err != nil && ctx.Err() == nil {
				return err
			}
		}
	}
}
