//go:build integration

package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func TestIdentity(t *testing.T) {
	c, pool := database(t)
	ctx := t.Context()
	check(t, c.Set("identity.login_rate_limit.attempts", 6))
	service := identity.New(c, pool).Service
	const password = "test-passphrase"
	admin := func(cmd app.AdminCommand) string { v, e := service.Admin(ctx, cmd, password); check(t, e); return v }
	admin(app.AdminCommand{Action: "create-desk", Code: "D1", Name: "Первый"})
	uid := admin(app.AdminCommand{Action: "create-user", Name: "Диспетчер", Login: "alice", Role: "dispatcher", Desks: []string{"D1"}, Zone: "Europe/Moscow"})
	key := admin(app.AdminCommand{Action: "create-api-key", Role: "tms_integration", Name: "ТМС"})
	url := launch(t, c, "api") + "/v1/auth/"
	call := func(path, body, token string, want int, code string) string {
		t.Helper()
		n, v, e := request(t, url+path, body, token)
		check(t, e)
		if n != want || !strings.Contains(v, code) {
			t.Fatalf("%s: %d вместо %d, ожидался %s", path, n, want, code)
		}
		return v
	}
	call("me", "", key, 403, "permission_denied")
	p, e := service.Authenticate(ctx, key)
	check(t, e)
	admin(app.AdminCommand{Action: "revoke-api-key", ID: p.ID})
	call("me", "", key, 401, "unauthenticated")
	for _, user := range []string{"unknown", "alice"} {
		call("login", `{"login":"`+user+`","password":"incorrect"}`, "", 401, "invalid_credentials")
	}
	body := `{"login":" ALICE ","password":"` + password + `"}`
	login := func() string {
		v := call("login", body, "", 200, uid)
		var r struct {
			Token string `json:"access_token"`
		}
		check(t, json.Unmarshal([]byte(v), &r))
		if len(r.Token) != 48 {
			t.Fatal("формат токена")
		}
		return r.Token
	}
	token := login()
	call("me", "", token, 200, "D1")
	call("logout", "{}", token, 200, "{}")
	call("me", "", token, 401, "unauthenticated")
	for _, q := range []string{"UPDATE identity_sessions SET expires_at=now()", "UPDATE identity_sessions SET last_seen_at=now()-interval '3 hours'"} {
		token = login()
		_, e = pool.Exec(ctx, q)
		check(t, e)
		call("me", "", token, 401, "unauthenticated")
	}
	token = login()
	admin(app.AdminCommand{Action: "disable-user", Login: "alice"})
	call("me", "", token, 401, "unauthenticated")
	call("login", body, "", 403, "user_disabled")
	call("login", body, "", 429, "too_many_attempts")
	var count int
	check(t, pool.QueryRow(ctx, "SELECT count(*) FROM audit_entries WHERE action='identity.login'").Scan(&count))
	if count != 4 {
		t.Fatal(count)
	}
	if _, e = xid.Parse(uid); e != nil {
		t.Fatal(e)
	}
}
