package bootstrap

import (
	"context"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
)

func (a App) workers(g *runner.Group, j jobs, trips trip.Module, fc forecast.Module, mon monitoring.Module, dec decision.Module, reg regulation.Module) error {
	c := a.Config
	enabled := c.Strings("workers.enabled")
	j.start("prediction_expiry", 30*time.Second, fc.Server.Service.DB.Expire)
	j.start("situation_rescorer", c.Duration("monitoring.rescore_interval"), mon.Server.Service.Tick)
	for name, period := range map[string]time.Duration{"tms_dispatcher": time.Second, "tms_reconciler": 5 * time.Second} {
		j.start(name, period, func(ctx context.Context) error { return dec.Server.Service.Tick(ctx, name == "tms_dispatcher") })
	}
	j.start("index_watchdog", time.Minute, reg.Server.Service.Watch)
	if reg.Server.Service.Files != nil {
		j.start("object_gc", 24*time.Hour, func(ctx context.Context) error {
			return reg.Storage.Orphans(ctx, reg.Server.Service.Clock.Now().Add(-24*time.Hour), reg.Server.Service.DB.Referenced)
		})
	}
	if len(c.Strings("kafka.brokers")) == 0 {
		return nil
	}
	dlq := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "idf_kafka_dlq_total", Help: "Сообщения, перенесённые в DLQ"}, []string{"topic"})
	a.Metrics.MustRegister(dlq)
	start := func(name, topic string, manager tx.Manager, register func(*kafka.ConsumerGroup)) error {
		consumer, e := kafka.Consumer(c, manager, name, topic)
		if e != nil {
			return e
		}
		consumer.OnDLQ = func(topic string) { dlq.WithLabelValues(topic).Inc() }
		register(consumer)
		g.Go(func(ctx context.Context) error {
			defer consumer.Close()
			err := consumer.Run(logger.With(ctx, a.Log.With("consumer", name)))
			if ctx.Err() != nil {
				return nil
			}
			return err
		})
		return nil
	}
	if slices.Contains(enabled, "consumers") {
		manager := postgres.Manager{Pool: a.Pool}
		if e := start("core.regulation.index-results", "idf.regulation.index-results.v1", manager, reg.Register); e != nil {
			return e
		}
		for _, name := range []string{"trip", "forecast", "decision"} {
			if e := start("core.monitoring."+name+"-events", "idf."+name+".events.v1", manager, mon.Events.Register); e != nil {
				return e
			}
		}
		if e := start("core.trip.decision-events", "idf.decision.events.v1", manager, trips.Register); e != nil {
			return e
		}
		if e := start("core.forecast.trip-events", "idf.trip.events.v1", manager, fc.Events.Register); e != nil {
			return e
		}
		if e := start("core.forecast.results", "idf.forecast.prediction-results.v1", manager, fc.Events.Register); e != nil {
			return e
		}
	}
	if slices.Contains(enabled, "forecast_bridge") && c.String("forecast.mode") == "http_bridge" {
		for range c.Int("forecast.bridge.concurrency") {
			if e := start("core.forecast.bridge", "idf.forecast.prediction-requests.v1", nil, func(group *kafka.ConsumerGroup) {
				group.Handle("idf.events.v1.VisitPredictionRequested", fc.Bridge(group))
			}); e != nil {
				return e
			}
		}
	}
	return nil
}
