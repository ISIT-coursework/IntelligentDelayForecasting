//go:build integration || e2e

package integration

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func TestRegulation(t *testing.T) {
	c, pool := database(t)
	ctx := authctx.With(t.Context(), authctx.Principal{ID: xid.V7{}.New(), Role: "analyst", Kind: "user"})
	id := xid.V7{}.New().String()
	_, e := pool.Exec(ctx, "INSERT INTO trip_recipients(id,code,created_at,updated_at) VALUES($1,'R',now(),now())", id)
	check(t, e)
	addr := minioEndpoint(t)
	check(t, c.Set("s3.endpoint", addr))
	check(t, c.Set("s3.access_key", "minioadmin"))
	check(t, c.Set("s3.secret_key", "minioadmin"))
	m := regulation.New(c, pool, trip.New(c, pool).Store)
	svc := m.Server.Service
	check(t, m.Err)
	check(t, m.Storage.Client.MakeBucket(ctx, m.Storage.Bucket, minio.MakeBucketOptions{}))
	d, e := svc.Create(ctx, domain.Document{Title: "Правила", Recipient: id, Type: "Приёмка"})
	check(t, e)
	upload := func(label string, year int, success bool) domain.Version {
		v, err := svc.Upload(ctx, domain.Version{Doc: d.ID, Label: label, File: "test.md", Format: "markdown", From: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)}, []byte("Правила"))
		check(t, err)
		b, err := svc.Files.Get(ctx, v)
		check(t, err)
		if string(b) != "Правила" {
			t.Fatal("файл повреждён")
		}
		r := domain.Result{Job: v.Job, Attempt: v.Attempt, ID: v.ID, Outcome: "succeeded", SHA: v.SHA, At: svc.Clock.Now()}
		if !success {
			r.SHA = "mismatch"
		}
		check(t, svc.Complete(ctx, r))
		check(t, svc.Complete(ctx, r))
		v, err = svc.Version(ctx, d.ID, v.ID)
		check(t, err)
		return v
	}
	v := upload("1", 2025, true)
	if _, e = svc.Version(authctx.With(ctx, authctx.Principal{Role: "dispatcher"}), d.ID, v.ID); !errors.Is(e, domain.Missing) {
		t.Fatal(e)
	}
	_, _, e = svc.Change(ctx, d.ID, v.ID, "publish", "")
	check(t, e)
	failed := upload("2", 2026, false)
	if failed.Status != "index_failed" {
		t.Fatal(failed.Status)
	}
	allowed, e := m.Allowed(ctx, id, failed.From)
	check(t, e)
	if allowed[v.ID] != d.ID || len(allowed) != 1 {
		t.Fatal(allowed)
	}
	third := upload("3", 2027, true)
	_, old, e := svc.Change(ctx, d.ID, third.ID, "publish", "")
	check(t, e)
	if old == nil || old.To.Format(time.DateOnly) != "2026-12-31" {
		t.Fatal(old)
	}
	fourth := upload("4", 2026, true)
	if _, _, e = svc.Change(ctx, d.ID, fourth.ID, "publish", ""); e == nil {
		t.Fatal("пересечение")
	}
	_, _, e = svc.Change(ctx, d.ID, third.ID, "withdraw", "Изменены условия")
	check(t, e)
	allowed, e = m.Allowed(ctx, id, third.From)
	check(t, e)
	if len(allowed) != 0 {
		t.Fatal(allowed)
	}
}

func minioEndpoint(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	ctr, e := testcontainers.Run(ctx, "minio/minio:RELEASE.2025-09-07T16-13-09Z-cpuv1", testcontainers.WithCmd("server", "/data"), testcontainers.WithExposedPorts("9000/tcp"), testcontainers.WithWaitStrategy(wait.ForHTTP("/minio/health/ready").WithPort("9000/tcp")))
	testcontainers.CleanupContainer(t, ctr)
	check(t, e)
	addr, e := ctr.PortEndpoint(ctx, "9000/tcp", "")
	check(t, e)

	return addr
}
func TestDemo(t *testing.T) {
	c, pool := database(t)
	addr := minioEndpoint(t)
	check(t, c.Set("s3.endpoint", addr))
	check(t, c.Set("s3.access_key", "minioadmin"))
	check(t, c.Set("s3.secret_key", "minioadmin"))
	reg := regulation.New(c, pool, trip.New(c, pool).Store)
	check(t, reg.Err)
	check(t, reg.Storage.Client.MakeBucket(t.Context(), reg.Storage.Bucket, minio.MakeBucketOptions{}))
	cmd := exec.CommandContext(t.Context(), "go", "run", "./cmd/core", "import", "demo")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GOPROXY=off", "IDF_S3__ENDPOINT="+addr, "IDF_S3__ACCESS_KEY=minioadmin", "IDF_S3__SECRET_KEY=minioadmin", "IDF_APP__ENV=local", "IDF_S3__USE_SSL=false")
	cmd.Stdin = strings.NewReader("local-demo-password\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if e := cmd.Run(); e != nil {
		t.Fatalf("%v %s", e, stderr.String())
	}
	var trips, visits, versions int
	check(t, pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM trip_trips),(SELECT count(*) FROM trip_visits),(SELECT count(*) FROM regulation_versions WHERE status='indexing')").Scan(&trips, &visits, &versions))
	if trips != 200 || visits != 1000 || versions != 5 {
		t.Fatal(trips, visits, versions)
	}
}
