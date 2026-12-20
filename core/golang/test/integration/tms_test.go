//go:build integration || e2e

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func TestTMS(t *testing.T) {
	c, pool := database(t)
	ctx := t.Context()
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path == "/v1/reception-reschedule-requests" {
			_, _ = fmt.Fprintf(w, `{"request_id":"%s","status":"confirmed","external_operation_id":"EXT2","slot":{"external_slot_id":"SLOT1","window":{"start":"2027-01-02T10:00:00Z","end":"2027-01-02T11:00:00Z"}}}`, r.Header.Get("X-Request-ID"))
			return
		}
		mu.Lock()
		calls = append(calls, r.Header.Get("X-Request-ID")+":"+r.Header.Get("Idempotency-Key"))
		n := len(calls)
		mu.Unlock()
		if n == 1 {
			time.Sleep(300 * time.Millisecond)
			return
		}
		_, _ = fmt.Fprintf(w, `{"request_id":"%s","status":"accepted","external_operation_id":"EXT"}`, r.Header.Get("X-Request-ID"))
	}))
	t.Cleanup(server.Close)
	check(t, c.Set("decision.tms.base_url", server.URL))
	check(t, c.Set("decision.submit_inline_timeout", "120ms"))
	svc := identity.New(c, pool).Service
	admin := func(cmd app.AdminCommand) string {
		v, err := svc.Admin(ctx, cmd, "test-passphrase")
		check(t, err)
		return v
	}
	admin(app.AdminCommand{Action: "create-desk", Code: "D", Name: "Участок"})
	admin(app.AdminCommand{Action: "create-user", Login: "alice", Name: "Диспетчер", Role: "dispatcher", Desks: []string{"D"}, Zone: "UTC"})
	tms := admin(app.AdminCommand{Action: "create-api-key", Role: "tms_integration", Name: "ТМС"})
	login, e := svc.Login(ctx, "alice", "test-passphrase")
	check(t, e)
	url := launch(t, c, "api") + "/v1/"
	call := func(path, body, token string, want int) string {
		t.Helper()
		n, v, err := request(t, url+path, body, token)
		check(t, err)
		if n != want {
			t.Fatalf("%s %d %s", path, n, v)
		}
		return v
	}
	now := clock.System{}.Now()
	call("integrations/tms/trip-plans", fmt.Sprintf(`{"plans":[{"event_id":"p","external_trip_id":"T1","revision":5,"desk_code":"D","status":"in_progress","origin":{"name":"Склад","lat":56,"lon":38},"distance_km":100,"trip_start":"%s","visits":[{"external_visit_id":"V","sequence":1,"recipient":{"code":"R","reception_point_code":"P"},"location":{"name":"Адрес","lat":56,"lon":38},"planned_arrival":"%s"}]}]}`, now.Add(-time.Hour).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339)), tms, 200)
	trips := trip.New(c, pool)
	fc := forecast.New(c, pool, trips, nil)
	mon := monitoring.New(c, pool, trips, fc, trips.Server, fc.Server)
	dec := decision.New(c, pool, trips, mon, trips.Server, fc.Server, nil).Server.Service
	check(t, mon.Server.Service.Tick(ctx))
	var sid, vid string
	check(t, pool.QueryRow(ctx, "SELECT id,visit_id FROM monitoring_situations").Scan(&sid, &vid))
	for range 2 {
		v := call("situations/"+sid+"/recommendations", "{}", login.Token, 201)
		if !strings.Contains(v, "NO_SOURCES") {
			t.Fatal(v)
		}
	}
	var issues int
	check(t, pool.QueryRow(ctx, "SELECT count(*) FROM regulation_issues").Scan(&issues))
	if issues != 1 {
		t.Fatal(issues)
	}
	var rec string
	check(t, pool.QueryRow(ctx, "SELECT id FROM advisory_recommendations ORDER BY created_at DESC LIMIT 1").Scan(&rec))
	call("recommendations/"+rec, "", login.Token, 200)
	path := "situations/" + sid + "/decisions"
	call(path, fmt.Sprintf(`{"idempotency_key":"%s","plan_version":"1","kind":"DECISION_KIND_NO_ACTION","rationale":"оставить план"}`, xid.V7{}.New()), login.Token, 201)
	admin(app.AdminCommand{Action: "create-desk", Code: "D2", Name: "Другой участок"})
	for user, desk := range map[string]string{"bob": "D", "carol": "D2"} {
		admin(app.AdminCommand{Action: "create-user", Login: user, Name: user, Role: "dispatcher", Desks: []string{desk}, Zone: "UTC"})
		other, err := svc.Login(ctx, user, "test-passphrase")
		check(t, err)
		if strings.Contains(call("decisions", "", other.Token, 200), "DECISION_KIND_NO_ACTION") != (desk == "D") {
			t.Fatal("доступ к решению", desk)
		}
	}
	body := fmt.Sprintf(`{"idempotency_key":"%s","plan_version":"1","kind":"DECISION_KIND_PLAN_CHANGE","plan_change":{"changes":[{"visit_id":"%s","cancel":true}]},"rationale":"reason","recommendation_id":"%s","recommendation_outcome":"RECOMMENDATION_OUTCOME_REJECTED"}`, xid.V7{}.New(), vid, rec)
	call(path, strings.Replace(body, `"1"`, `"2"`, 1), login.Token, 409)
	v := call(path, body, login.Token, 201)
	if !strings.Contains(v, "OPERATION_STATE_UNKNOWN") {
		t.Fatal(v)
	}
	var response struct {
		Operation struct {
			ID       string `json:"id"`
			Request  string `json:"request_id"`
			Decision string `json:"decision_id"`
		} `json:"operation"`
	}
	check(t, json.Unmarshal([]byte(v), &response))
	op := response.Operation
	for range 3 {
		if !strings.Contains(call(path, body, login.Token, 200), "replayed") {
			t.Fatal("нет повтора")
		}
	}
	call(path, strings.Replace(body, "reason", "другое", 1), login.Token, 409)
	check(t, dec.Tick(ctx, true))
	mu.Lock()
	n := len(calls)
	mu.Unlock()
	if n != 1 {
		t.Fatal(n)
	}
	call("tms-operations/"+op.ID+"/reconcile", "{}", login.Token, 200)
	check(t, dec.Tick(ctx, true))
	mu.Lock()
	valid := len(calls) == 2 && calls[0] == calls[1]
	mu.Unlock()
	if !valid {
		t.Fatal("изменились ключи")
	}
	callback := fmt.Sprintf(`{"updates":[{"event_id":"event","request_id":"%s","external_operation_id":"EXT","status":"TMS_OPERATION_STATUS_CONFIRMED","occurred_at":"2026-01-02T10:00:00Z"}]}`, op.Request)
	for _, want := range []string{"UPDATED", "DUPLICATE"} {
		v = call("integrations/tms/operation-updates", callback, tms, 200)
		if !strings.Contains(v, want) {
			t.Fatal(v)
		}
	}
	for _, p := range []string{"decisions", "decisions/" + op.Decision, "decisions/" + op.Decision + "/trace", "tms-operations", "tms-operations/" + op.ID, "situations/" + sid} {
		if !strings.Contains(call(p, "", login.Token, 200), op.ID) {
			t.Fatal(p)
		}
	}
	window := fmt.Sprintf(`{"idempotency_key":"%s","plan_version":"1","kind":"DECISION_KIND_RECEPTION_RESCHEDULE","reschedule":{"reason_code":"delay_risk","proposed_window":{"start":"%s","end":"%s"}},"rationale":"перенос"}`, xid.V7{}.New(), now.Add(time.Hour).Format(time.RFC3339), now.Add(2*time.Hour).Format(time.RFC3339))
	if result := call(path, window, login.Token, 201); !strings.Contains(result, "SLOT1") || !strings.Contains(result, "OPERATION_STATE_CONFIRMED") {
		t.Fatal(result)
	}
	_, e = pool.Exec(ctx, "UPDATE decision_operations SET state='sending',sending_deadline=now()+interval '1 minute',completed_at=NULL WHERE id=$1", op.ID)
	check(t, e)
	check(t, dec.Tick(ctx, false))
	var state string
	check(t, pool.QueryRow(ctx, "SELECT state FROM decision_operations WHERE id=$1", op.ID).Scan(&state))
	if state != "sending" {
		t.Fatal(state)
	}
	_, e = pool.Exec(ctx, "UPDATE decision_operations SET sending_deadline=now()-interval '1 minute' WHERE id=$1", op.ID)
	check(t, e)
	check(t, dec.Tick(ctx, false))
	check(t, pool.QueryRow(ctx, "SELECT state FROM decision_operations WHERE id=$1", op.ID).Scan(&state))
	if state != "unknown" {
		t.Fatal(state)
	}
}
