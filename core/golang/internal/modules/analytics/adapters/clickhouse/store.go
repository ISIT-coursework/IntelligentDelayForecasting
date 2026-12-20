package clickhouse

import (
	"context"
	"math"
	"time"

	ch "github.com/ClickHouse/clickhouse-go/v2"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics/app"
)

type Store struct{ Conn ch.Conn }

func Open(dsn string, timeout time.Duration) (Store, error) {
	if dsn == "" {
		return Store{}, nil
	}
	o, e := ch.ParseDSN(dsn)
	if e != nil {
		return Store{}, app.Unavailable(e)
	}
	o.ReadTimeout = timeout
	o.DialTimeout = timeout
	if o.Settings == nil {
		o.Settings = ch.Settings{}
	}
	o.Settings["max_execution_time"] = int(math.Ceil(timeout.Seconds()))
	c, e := ch.Open(o)
	if e != nil {
		return Store{}, app.Unavailable(e)
	}
	return Store{c}, nil
}

func (s Store) Close() error {
	if s.Conn != nil {
		return s.Conn.Close()
	}
	return nil
}

func (s Store) Freshness(ctx context.Context, report string) (time.Time, error) {
	var at time.Time
	if s.Conn == nil {
		return at, app.Unavailable(nil)
	}
	e := s.Conn.QueryRow(ctx, `SELECT ifNull(min(synced_at),toDateTime(0)) FROM idf_analytics.freshness WHERE source IN ('visits','plans','trips','recipients','facts','predictions') OR (?!='quality' AND source IN ('decisions','operations')) OR (?='overview' AND source='recommendations')`, report, report).Scan(&at)
	return at, e
}

func selection(f app.Filter) (string, []any) {
	q := "SELECT * FROM idf_analytics.visits WHERE planned_arrival>=? AND planned_arrival<?"
	args := []any{f.From, f.To.AddDate(0, 0, 1)}
	if f.Recipient != "" {
		q += " AND recipient_id=?"
		args = append(args, f.Recipient)
	}
	if f.Desk != "" {
		q += " AND desk_id=?"
		args = append(args, f.Desk)
	}
	return q, args
}

func (s Store) Overview(ctx context.Context, f app.Filter) (app.Overview, error) {
	q, args := selection(f)
	v := app.Overview{Kinds: map[string]int64{}, States: map[string]int64{}}
	e := s.Conn.QueryRow(ctx, `WITH selected AS (`+q+`), ids AS (SELECT visit_id FROM selected)
SELECT toInt64(uniqExact(trip_id)),toInt64(count()),toInt64(count(actual_arrival)),toInt64(countIf(delayed=1)),
(SELECT toInt64(count()) FROM idf_analytics.recommendations WHERE visit_id IN ids),
(SELECT toInt64(count()) FROM idf_analytics.predictions WHERE visit_id IN ids),
(SELECT toInt64(countIf(above_threshold=1)) FROM idf_analytics.predictions WHERE visit_id IN ids),
(SELECT toFloat64(avgOrDefault(assumeNotNull(delay_probability))) FROM idf_analytics.predictions WHERE visit_id IN ids)
FROM selected`, args...).Scan(&v.Trips, &v.Visits, &v.Arrived, &v.Delayed, &v.Recommendations, &v.Predictions, &v.Above, &v.Mean)
	if e != nil {
		return v, e
	}
	rows, e := s.Conn.Query(ctx, `WITH ids AS (SELECT visit_id FROM (`+q+`))
SELECT 'decision',kind,toInt64(count()) FROM idf_analytics.decisions WHERE visit_id IN ids GROUP BY kind
UNION ALL SELECT 'operation',state,toInt64(count()) FROM idf_analytics.operations WHERE visit_id IN ids GROUP BY state`, args...)
	if e != nil {
		return v, e
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var source, key string
		var n int64
		if e = rows.Scan(&source, &key, &n); e != nil {
			return v, e
		}
		if source == "decision" {
			v.Kinds[key] = n
			v.Decisions += n
		} else {
			v.States[key] = n
		}
	}
	return v, rows.Err()
}

func (s Store) Quality(ctx context.Context, f app.Filter, model string, t float64) ([]app.Model, error) {
	q, args := selection(f)
	rows, e := s.Conn.Query(ctx, `WITH pairs AS (
SELECT v.visit_id, p.model_version AS version, toUInt8(assumeNotNull(v.delayed)) AS y,
toFloat64(argMax(assumeNotNull(p.delay_probability),(p.snapshot_as_of,p.accepted_at,p.prediction_id))) AS prob
FROM (`+q+`) v INNER JOIN idf_analytics.predictions p ON v.visit_id=p.visit_id
WHERE p.snapshot_as_of<v.actual_arrival AND (?='' OR p.model_version=?) GROUP BY v.visit_id,version,y)
SELECT version,least(9,toInt64(floor(prob*10))) AS bucket,toInt64(count()),toInt64(sum(y)),toInt64(countIf(prob>=? AND y=1)),toInt64(countIf(prob>=? AND y=0)),sum(prob),sum(pow(prob-y,2))
FROM pairs GROUP BY version,bucket ORDER BY version,bucket`, append(args, model, model, t, t)...)
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }()
	var list []app.Model
	for rows.Next() {
		var version string
		var i int64
		var b app.Bin
		if e = rows.Scan(&version, &i, &b.Count, &b.Positives, &b.TP, &b.FP, &b.Sum, &b.Loss); e != nil {
			return nil, e
		}
		if len(list) == 0 || list[len(list)-1].Version != version {
			list = append(list, app.Model{Version: version})
		}
		list[len(list)-1].Bins[i] = b
	}
	return list, rows.Err()
}

func (s Store) Records(ctx context.Context, f app.Filter, cur app.Cursor, n int) ([]app.Record, error) {
	q, args := selection(f)
	if cur.ID != "" {
		q += " AND (planned_arrival,visit_id)>(fromUnixTimestamp64Micro(?),toUUID(?))"
		args = append(args, cur.At.UnixMicro(), cur.ID)
	}
	rows, e := s.Conn.Query(ctx, `WITH page AS (`+q+` ORDER BY planned_arrival,visit_id LIMIT ?),ids AS (SELECT visit_id FROM page)
SELECT toString(v.trip_id),v.external_trip_id,toString(v.visit_id),toInt32(v.sequence),v.recipient_code,v.planned_arrival,v.actual_arrival,p.prob,ifNull(p.model,''),toInt32(ifNull(d.total,0)),ifNull(o.last_state,'')
FROM page v LEFT JOIN (SELECT visit_id,toNullable(toFloat64(argMax(delay_probability,(snapshot_as_of,prediction_id)))) prob,argMax(model_version,(snapshot_as_of,prediction_id)) model FROM idf_analytics.predictions WHERE visit_id IN ids GROUP BY visit_id) p USING visit_id
LEFT JOIN (SELECT visit_id,count() total FROM idf_analytics.decisions WHERE visit_id IN ids GROUP BY visit_id) d USING visit_id
LEFT JOIN (SELECT visit_id,argMax(state,(created_at,id)) last_state FROM idf_analytics.operations WHERE visit_id IN ids GROUP BY visit_id) o USING visit_id
ORDER BY v.planned_arrival,v.visit_id`, append(args, n)...)
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }()
	var list []app.Record
	for rows.Next() {
		var v app.Record
		if e = rows.Scan(&v.Trip, &v.External, &v.Visit, &v.Sequence, &v.Code, &v.Planned, &v.Actual, &v.Probability, &v.Version, &v.Decisions, &v.State); e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
