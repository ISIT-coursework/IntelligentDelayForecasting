package bootstrap

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

type jobs struct {
	slots    chan struct{}
	app      App
	group    *runner.Group
	runs     *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func (a App) newJobs(g *runner.Group) jobs {
	j := jobs{slots: make(chan struct{}, a.Config.Int("postgres.max_conns")/2), app: a, group: g, runs: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "idf_job_runs_total", Help: "Итерации фоновых задач"}, []string{"job", "result"}), duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "idf_job_duration_seconds", Help: "Время выполнения фоновых задач", Buckets: []float64{.05, .1, .25, .5, 1, 2, 5, 10, 15, 30}}, []string{"job"})}
	a.Metrics.MustRegister(j.runs, j.duration)
	return j
}

func (j jobs) start(name string, period time.Duration, fn func(context.Context) error) {
	if !slices.Contains(j.app.Config.Strings("workers.enabled"), name) {
		return
	}
	j.group.Go(func(ctx context.Context) error {
		log := j.app.Log.With("job", name)
		log.InfoContext(ctx, "Задача запущена")
		defer log.InfoContext(ctx, "Задача остановлена")
		return runner.Every(ctx, period, func(ctx context.Context) error {
			start := clock.System{}.Now()
			var err error
			result := "ok"
			switch name {
			case "situation_rescorer", "index_watchdog", "session_cleanup", "object_gc", "retention", "tms_reconciler":
				// Оставляем соединения для самих задач.
				select {
				case j.slots <- struct{}{}:
					defer func() { <-j.slots }()
				case <-ctx.Done():
					return ctx.Err()
				}
				var acquired bool
				acquired, err = postgres.TryJob(ctx, j.app.Pool, name, fn)
				if !acquired {
					result = "skipped"
				}
			default:
				err = fn(ctx)
			}
			if err != nil && ctx.Err() == nil {
				result = "error"
				log.ErrorContext(ctx, "Ошибка фоновой задачи, повтор по расписанию", "error_type", fmt.Sprintf("%T", err))
			}
			j.duration.WithLabelValues(name).Observe(time.Since(start).Seconds())
			j.runs.WithLabelValues(name, result).Inc()
			return nil
		})
	})
}
