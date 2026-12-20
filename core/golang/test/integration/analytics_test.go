//go:build integration || e2e

package integration

import (
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/genproto/googleapis/type/date"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/analytics/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

func TestAnalytics(t *testing.T) {
	ctx := t.Context()
	c, e := testcontainers.Run(ctx, "clickhouse/clickhouse-server:26.3.12.3", testcontainers.WithEnv(map[string]string{"CLICKHOUSE_USER": "tester", "CLICKHOUSE_PASSWORD": "localtest", "CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT": "1"}), testcontainers.WithExposedPorts("9000/tcp"), testcontainers.WithWaitStrategy(wait.ForListeningPort("9000/tcp")))
	testcontainers.CleanupContainer(t, c)
	check(t, e)
	addr, e := c.PortEndpoint(ctx, "9000/tcp", "")
	check(t, e)
	t.Setenv("IDF_CLICKHOUSE__DSN", "clickhouse://tester:localtest@"+addr+"/default")
	cfg, e := config.Load("../../configs/config.example.yaml")
	check(t, e)
	m, e := analytics.New(cfg)
	check(t, e)
	defer m.Store.Close()
	run := func(q string) { t.Helper(); check(t, m.Store.Conn.Exec(ctx, q)) }
	run("CREATE DATABASE idf_raw")
	for name, cols := range map[string]string{
		"trip_visits":              "id UUID,trip_id UUID,recipient_id UUID",
		"trip_trips":               "id UUID,external_trip_id String,desk_id UUID,current_plan_version Int64",
		"trip_visit_plans":         "visit_id UUID,plan_version Int64,sequence Int32,planned_arrival_utc DateTime64(6,'UTC')",
		"trip_visit_facts":         "visit_id UUID,type String,occurred_at_utc DateTime64(6,'UTC')",
		"trip_recipients":          "id UUID,code String",
		"forecast_predictions":     "id UUID,visit_id UUID,trip_id UUID,snapshot_as_of DateTime64(6,'UTC'),status String,delay_probability Nullable(Float64),above_threshold Bool,model_version String,feature_set_version String,accepted_at DateTime64(6,'UTC')",
		"decision_decisions":       "id UUID,situation_id UUID,trip_id UUID,visit_id UUID,kind String,decided_at DateTime",
		"decision_operations":      "id UUID,trip_id UUID,visit_id UUID,kind String,state String,created_at DateTime,completed_at Nullable(DateTime)",
		"advisory_recommendations": "id UUID,situation_id UUID,visit_id UUID,status String,created_at DateTime",
	} {
		run("CREATE TABLE idf_raw." + name + " (" + cols + ",_peerdb_is_deleted UInt8 DEFAULT 0,_peerdb_synced_at DateTime DEFAULT 1700000010) ENGINE=ReplacingMergeTree ORDER BY " + strings.Split(cols, " ")[0])
	}
	views, e := os.ReadFile("../../../deploy/clickhouse/init/001_views.sql")
	check(t, e)
	for _, q := range strings.Split(string(views), ";") {
		if strings.TrimSpace(q) != "" {
			run(q)
		}
	}
	const id = "'00000000-0000-0000-0000-000000000001'"
	const second = "'00000000-0000-0000-0000-000000000002'"
	run("INSERT INTO idf_raw.trip_trips (id,current_plan_version,desk_id) VALUES (" + id + ",1," + id + ")")
	run("INSERT INTO idf_raw.trip_recipients (id,code) VALUES (" + id + ",'ABC')")
	for _, i := range []string{id, second} {
		run("INSERT INTO idf_raw.trip_visits (id,trip_id,recipient_id) VALUES (" + i + "," + id + "," + id + ")")
		run("INSERT INTO idf_raw.trip_visit_plans (visit_id,plan_version,sequence,planned_arrival_utc) VALUES (" + i + ",1,1,'2026-02-01 11:00:00')")
	}
	run("INSERT INTO idf_raw.trip_visit_facts (visit_id,type,occurred_at_utc,_peerdb_synced_at) VALUES (" + id + ",'departed','2026-02-01 11:30:00',1700000000)")
	run("INSERT INTO idf_raw.forecast_predictions (id,visit_id,snapshot_as_of,status,delay_probability,above_threshold,model_version) VALUES (" + id + "," + id + ",'2026-02-01 10:00:00','superseded',0.8,true,'v2'),(" + second + "," + id + ",'2026-02-01 11:30:00','current',0.1,false,'v2')")
	run("INSERT INTO idf_raw.decision_decisions (id,visit_id,kind) VALUES (" + id + "," + id + ",'wait')")
	d := &date.Date{Year: 2026, Month: 2, Day: 1}
	p := &pb.Period{From: d, To: d}
	verify := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v %v", err, errors.Unwrap(err))
		}
	}
	// Для отчётов достаточно прав на представления. Сырые таблицы закрыты.
	run("CREATE USER reader IDENTIFIED BY 'fixture-only'")
	run("GRANT SELECT ON idf_analytics.* TO reader")
	check(t, cfg.Set("clickhouse.dsn", "clickhouse://reader:fixture-only@"+addr+"/idf_analytics"))
	reader, e := analytics.New(cfg)
	check(t, e)
	defer reader.Store.Close()
	if err := reader.Store.Conn.Exec(ctx, "SELECT count() FROM idf_raw.trip_visits"); err == nil || !strings.Contains(err.Error(), "497") {
		t.Fatalf("ожидался отказ в чтении таблицы: %v", err)
	}
	o, e := reader.Server.GetDelayOverview(ctx, &pb.GetDelayOverviewRequest{Period: p, DeskId: strings.Trim(id, "'")})
	verify(e)
	if o.Overview.Visits != 2 || o.Overview.DelayRate != 1 || o.Overview.Predictions != 2 || o.Overview.DecisionsByKind["wait"] != 1 || !o.Replica.DataAsOf.AsTime().Equal(time.Unix(1700000000, 0)) {
		t.Fatal(o)
	}
	q, e := reader.Server.GetPredictionQuality(ctx, &pb.GetPredictionQualityRequest{Period: p})
	verify(e)
	if len(q.Models) != 1 || q.Models[0].Calibration[8].Count != 1 || q.Models[0].TruePositives != 1 || math.Abs(q.Models[0].BrierScore-0.04) > 1e-8 {
		t.Fatal(q)
	}
	r := &pb.ListVisitRecordsRequest{Period: p, Page: &common.PageRequest{PageSize: 1}}
	a, e := reader.Server.ListVisitRecords(ctx, r)
	verify(e)
	if len(a.Records) != 1 || !a.Records[0].GetDelayed() || a.Page.NextPageToken == "" {
		t.Fatal(a)
	}
	r.Page.PageToken = a.Page.NextPageToken
	b, e := reader.Server.ListVisitRecords(ctx, r)
	verify(e)
	if len(b.Records) != 1 || b.Records[0].Delayed != nil || b.Records[0].LastDelayProbability != nil || b.Page.NextPageToken != "" {
		t.Fatal(b)
	}
}
