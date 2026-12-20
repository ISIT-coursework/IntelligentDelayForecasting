//go:build integration || e2e

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
)

func TestImport(t *testing.T) {
	c, pool := database(t)
	ctx := t.Context()
	svc := identity.New(c, pool).Service
	admin := func(cmd app.AdminCommand) string {
		v, e := svc.Admin(ctx, cmd, "test-passphrase")
		check(t, e)
		return v
	}
	for _, desk := range []string{"A", "B"} {
		admin(app.AdminCommand{Action: "create-desk", Code: desk, Name: desk})
		admin(app.AdminCommand{Action: "create-user", Login: "user" + desk, Name: desk, Desks: []string{desk}, Role: "dispatcher", Zone: "UTC"})
	}
	key := admin(app.AdminCommand{Action: "create-api-key", Role: "tms_integration", Name: "TMS"})
	gps := admin(app.AdminCommand{Action: "create-api-key", Role: "telematics_integration", Name: "GPS"})
	url := launch(t, c, "api") + "/v1/"
	login, e := svc.Login(ctx, "usera", "test-passphrase")
	check(t, e)
	other, e := svc.Login(ctx, "userb", "test-passphrase")
	check(t, e)
	call := func(path, body, token string, want int) string {
		t.Helper()
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, url+path, nil)
		check(t, e)
		if body != "" {
			req, e = http.NewRequestWithContext(ctx, http.MethodPost, url+path, strings.NewReader(body))
			check(t, e)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		client := http.Client{Timeout: 120 * time.Second}
		resp, e := client.Do(req)
		check(t, e)
		defer resp.Body.Close()
		b, e := io.ReadAll(resp.Body)
		check(t, e)
		if resp.StatusCode != want {
			t.Fatalf("%s: %d %.500s", path, resp.StatusCode, b)
		}
		return string(b)
	}
	const path = "integrations/tms/trip-plans"
	const visit = `{"external_visit_id":"v%d","sequence":%d,"recipient":{"code":"R"},"location":{"name":"Адрес","lat":56,"lon":38},"planned_arrival":"2026-01-02T00:00:00Z"}`
	plan := func(n int, event string, rev int, customer string, visits int) string {
		v := fmt.Sprintf(visit, 1, 1)
		if visits == 2 {
			v += "," + fmt.Sprintf(visit, 2, 2)
		}
		return fmt.Sprintf(`{"event_id":"%s","external_trip_id":"T%d","revision":%d,"desk_code":"A","customer_name":"%s","status":"planned","origin":{"name":"База","lat":55,"lon":37},"distance_km":100,"trip_start":"2026-01-01T10:00:00Z","visits":[%s]}`, event, n, rev, customer, v)
	}
	batch := func(items ...string) string { return `{"plans":[` + strings.Join(items, ",") + `]}` }
	call(path, `{"extra":true}`, key, 400)
	items := make([]string, 1000)
	for i := range items {
		items[i] = plan(i, fmt.Sprint(i), 2, "Первый", 2)
	}
	at := clock.System{}.Now()
	result := call(path, batch(items...), key, 200)
	elapsed := time.Since(at)
	t.Log("Импорт 1000 рейсов", elapsed)
	if strings.Count(result, "ITEM_RESULT_CREATED") != 1000 || elapsed > 120*time.Second {
		t.Fatalf("%.300s", result)
	}
	if strings.Count(call(path, batch(items...), key, 200), "ITEM_RESULT_DUPLICATE") != 1000 {
		t.Fatal("дубли")
	}
	var response struct {
		Outcomes []struct {
			ID string `json:"object_id"`
		} `json:"outcomes"`
	}
	check(t, json.Unmarshal([]byte(result), &response))
	id := response.Outcomes[0].ID
	detail := "trips/" + id
	call(detail, "", other.Token, 404)
	if v := call(detail, "", login.Token, 200); strings.Count(v, "external_visit_id") != 2 {
		t.Fatal(v)
	}
	for _, tc := range []struct{ item, want string }{
		{plan(0, "x", 1, "A", 2), "ITEM_RESULT_STALE"},
		{plan(0, "y", 2, "B", 2), "revision_content_mismatch"},
		{plan(0, "z", 3, "Первый", 2), "ITEM_RESULT_UPDATED"},
		{plan(0, "w", 4, "Второй", 1), "ITEM_RESULT_UPDATED"},
		{strings.Replace(plan(0, "bad", 5, "Второй", 1), "10:00:00Z", "10:00:00.123", 1), "invalid_time_format"},
	} {
		if v := call(path, batch(tc.item), key, 200); !strings.Contains(v, tc.want) {
			t.Fatal(v)
		}
	}
	var n int
	check(t, pool.QueryRow(ctx, "SELECT count(*) FROM trip_visits WHERE trip_id=$1 AND status='cancelled'", id).Scan(&n))
	if n != 1 {
		t.Fatal(n)
	}
	if v := call(detail+"/plan-versions", "", login.Token, 200); strings.Count(v, "content_sha256") != 2 {
		t.Fatal(v)
	}
	for _, p := range []string{"trips?page.page_size=2", "recipients?query=R", detail + "/plan-versions/1"} {
		call(p, "", login.Token, 200)
	}
	v := call("integrations/telematics/positions", `{"positions":[{"event_id":"gps1","external_trip_id":"T0","observed_at":"2026-01-01T11:00:00Z","lat":55,"lon":37}]}`, gps, 200)
	if !strings.Contains(v, "accepted") {
		t.Fatal(v)
	}
	call(detail+"/positions", "", login.Token, 200)
	v = call("integrations/tms/visit-events", `{"events":[{"event_id":"f1","external_trip_id":"T0","external_visit_id":"v1","type":"TMS_VISIT_EVENT_TYPE_DEPARTED","occurred_at":"2026-01-02T10:00:00Z"}]}`, key, 200)
	if !strings.Contains(v, "CREATED") {
		t.Fatal(v)
	}
	if v = call(detail, "", login.Token, 200); !strings.Contains(v, "TRIP_STATUS_COMPLETED") {
		t.Fatal(v)
	}
	store := trip.New(c, pool).Store
	check(t, (postgres.Manager{Pool: pool}).WithinTx(ctx, func(ctx context.Context) error {
		sid, created, err := store.SaveSnapshot(ctx, id, "scheduled", "", clock.System{}.Now())
		if err != nil {
			return err
		}
		if created {
			return fmt.Errorf("повтор снимка")
		}
		call("snapshots/"+sid, "", login.Token, 200)
		call("snapshots/"+sid, "", other.Token, 404)
		return nil
	}))
	// Ревизия 4 убрала v2, ревизия 6 вернула: посещение снова PENDING; v1 (уже COMPLETED) не считается изменённым.
	if v := call(path, batch(plan(0, "readd", 6, "Второй", 2)), key, 200); !strings.Contains(v, "ITEM_RESULT_UPDATED") {
		t.Fatal(v)
	}
	var status string
	check(t, pool.QueryRow(ctx, "SELECT status FROM trip_visits WHERE trip_id=$1 AND external_visit_id='v2'", id).Scan(&status))
	if status != "pending" {
		t.Fatal(status)
	}
	var envelope string
	check(t, pool.QueryRow(ctx, "SELECT envelope::text FROM outbox_messages WHERE event_type='idf.events.v1.TripPlanAccepted' AND message_key=$1 ORDER BY created_at DESC,id DESC LIMIT 1", id).Scan(&envelope))
	if !strings.Contains(envelope, "added_visit_ids") || strings.Contains(envelope, "changed_visit_ids") {
		t.Fatal(envelope)
	}
}
