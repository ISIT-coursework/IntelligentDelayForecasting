package analytics

import (
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics/adapters/clickhouse"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

type Module struct {
	Server grpc.Server
	Store  clickhouse.Store
}

func New(c config.Config) (Module, error) {
	db, e := clickhouse.Open(c.String("clickhouse.dsn"), c.Duration("clickhouse.query_timeout"))
	return Module{Server: grpc.Server{DB: db, Days: c.Int("analytics.max_period_days"), Threshold: c.Float64("forecast.risk_threshold")}, Store: db}, e
}
