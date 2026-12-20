package outbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

type Metrics struct {
	Pool         *pgxpool.Pool
	pending, lag *prometheus.Desc
}

func NewMetrics(pool *pgxpool.Pool) *Metrics {
	return &Metrics{pool, prometheus.NewDesc("idf_outbox_pending", "Сообщения в очереди", nil, nil), prometheus.NewDesc("idf_outbox_lag_seconds", "Возраст старейшего сообщения", nil, nil)}
}
func (m *Metrics) Describe(out chan<- *prometheus.Desc) { out <- m.pending; out <- m.lag }
func (m *Metrics) Collect(out chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var n, age float64
	if err := m.Pool.QueryRow(ctx, "SELECT count(*)::float8,coalesce(extract(epoch from now()-min(created_at)),0)::float8 FROM outbox_messages WHERE published_at IS NULL").Scan(&n, &age); err != nil {
		out <- prometheus.NewInvalidMetric(m.pending, err)
		return
	}
	out <- prometheus.MustNewConstMetric(m.pending, prometheus.GaugeValue, n)
	out <- prometheus.MustNewConstMetric(m.lag, prometheus.GaugeValue, max(age, 0))
}
