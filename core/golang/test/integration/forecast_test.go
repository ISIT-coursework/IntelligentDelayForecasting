//go:build integration || e2e

package integration

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	broker "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
)

func TestForecast(t *testing.T) {
	c, pool := database(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	b, e := broker.Run(ctx, "confluentinc/cp-kafka:7.3.2")
	testcontainers.CleanupContainer(t, b)
	check(t, e)
	brokers, e := b.Brokers(ctx)
	check(t, e)
	check(t, c.Set("kafka.brokers", brokers))
	check(t, c.Set("kafka.client_id", "integration"))
	producer, e := kafka.New(c)
	check(t, e)
	defer producer.Close()
	topics := kmsg.NewPtrCreateTopicsRequest()
	for _, name := range []string{"trip.events", "decision.events", "forecast.prediction-requests", "forecast.prediction-results", "forecast.events", "monitoring.events", "regulation.index-results"} {
		for _, suffix := range []string{"", ".dlq"} {
			topics.Topics = append(topics.Topics, kmsg.CreateTopicsRequestTopic{Topic: "idf." + name + ".v1" + suffix, NumPartitions: 1, ReplicationFactor: 1})
		}
	}
	created, e := topics.RequestWith(ctx, producer)
	check(t, e)
	for _, topic := range created.Topics {
		if topic.ErrorCode != 0 {
			t.Fatal(topic.Topic, topic.ErrorCode)
		}
	}
	var mode atomic.Int32
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_, _ = io.WriteString(w, `{"model_sha256":"test"}`)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(body), "destination_lat") {
			t.Error("признаки")
		}
		switch mode.Load() {
		case 0:
			_, _ = io.WriteString(w, `{"delay_probability":0.53,"model_version":"stub-1"}`)
		case 1:
			_, _ = io.WriteString(w, `{"delay_probability":1.2,"model_version":"stub-1"}`)
		default:
			w.WriteHeader(503)
		}
	}))
	t.Cleanup(ml.Close)
	for k, v := range map[string]any{"forecast.bridge.base_url": ml.URL, "forecast.accepted_model_versions": []string{"stub-1"}, "forecast.bridge.concurrency": 1, "trip.snapshot.manual_cooldown": "1ms"} {
		check(t, c.Set(k, v))
	}
	svc := identity.New(c, pool).Service
	admin := func(cmd app.AdminCommand) string {
		v, err := svc.Admin(ctx, cmd, "test-passphrase")
		check(t, err)
		return v
	}
	admin(app.AdminCommand{Action: "create-desk", Code: "D", Name: "Участок"})
	admin(app.AdminCommand{Action: "create-user", Login: "alice", Name: "Диспетчер", Role: "dispatcher", Desks: []string{"D"}, Zone: "UTC"})
	tms := admin(app.AdminCommand{Action: "create-api-key", Role: "tms_integration", Name: "ТМС"})
	gps := admin(app.AdminCommand{Action: "create-api-key", Role: "telematics_integration", Name: "GPS"})
	login, e := svc.Login(ctx, "alice", "test-passphrase")
	check(t, e)
	url := launch(t, c, "all") + "/v1/"
	call := func(path, body, token string) string {
		t.Helper()
		n, v, err := request(t, url+path, body, token)
		check(t, err)
		if n != 200 {
			t.Fatalf("%s %d %s", path, n, v)
		}
		return v
	}
	call("integrations/tms/trip-plans", `{"plans":[{"event_id":"p","external_trip_id":"T1","revision":1,"desk_code":"D","status":"in_progress","origin":{"name":"Склад","lat":56,"lon":38},"distance_km":100,"trip_start":"2026-01-01T10:00:00Z","visits":[{"external_visit_id":"V","sequence":1,"recipient":{"code":"R"},"location":{"name":"Адрес","lat":56,"lon":38},"planned_arrival":"2026-01-02T00:00:00Z"}]}]}`, tms)
	var id, vid string
	check(t, pool.QueryRow(ctx, "SELECT trip_id,id FROM trip_visits").Scan(&id, &vid))
	path := "trips/" + id + "/forecast"
	call("integrations/telematics/positions", `{"positions":[{"event_id":"gps1","external_trip_id":"T1","observed_at":"2026-01-01T11:00:00Z","lat":55,"lon":37}]}`, gps)
	for i, want := range []string{"FORECAST_AVAILABILITY_AVAILABLE", "prediction_rejected_invalid", "prediction_service_unavailable"} {
		mode.Store(int32(i))
		if !strings.Contains(call(path+"/refresh", "{}", login.Token), "requested_visits") {
			t.Fatal("нет запроса")
		}
		for j := 0; ; j++ {
			var status string
			err := pool.QueryRow(ctx, "SELECT availability||reason_code FROM forecast_visit_state WHERE visit_id=$1", vid).Scan(&status)
			if err == nil && (status == "available" && i == 0 || strings.Contains(status, want)) {
				break
			}
			if j >= 150 {
				t.Fatalf("нет %s: %s %v", want, status, err)
			}
			time.Sleep(200 * time.Millisecond)
		}
		if i == 0 {
			var sid string
			for j := 0; j < 90; j++ {
				if pool.QueryRow(ctx, "SELECT id FROM monitoring_situations WHERE visit_id=$1", vid).Scan(&sid) == nil {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
			if sid == "" {
				t.Fatal("не открылась ситуация")
			}
			queue := call("situations", "", login.Token)
			if !strings.Contains(queue, sid) || !strings.Contains(queue, "high_delay_risk") {
				t.Fatal(queue)
			}
			card := call("situations/"+sid, "", login.Token)
			if !strings.Contains(card, "stub-1") || !strings.Contains(card, "last_position") {
				t.Fatal(card)
			}
		}
		v := call(path, "", login.Token)
		if !strings.Contains(v, want) || !strings.Contains(v, "above_threshold") || !strings.Contains(v, "METHOD_NOT_DEFINED") {
			t.Fatal(v)
		}
	}
	history := call(fmt.Sprintf("trips/%s/visits/%s/predictions", id, vid), "", login.Token)
	if !strings.Contains(history, "REJECTED_INVALID") || !strings.Contains(history, "CURRENT") {
		t.Fatal(history)
	}
}
