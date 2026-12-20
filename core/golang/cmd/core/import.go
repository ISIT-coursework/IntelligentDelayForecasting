package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/integration/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/migrations"
)

func importData(ctx context.Context, c config.Config, args []string) error {
	pool, e := postgres.Open(ctx, c)
	if e != nil {
		return e
	}
	defer pool.Close()
	if e = migrations.Run(ctx, pool, "check", io.Discard); e != nil {
		return e
	}
	r := new(pb.PublishTripPlansRequest)
	source := "import:demo"
	var analyst xid.ID
	switch {
	case len(args) == 3 && args[0] == "trips" && args[1] == "--file":
		path := args[2]
		b, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return err
		}
		if err = protojson.Unmarshal(b, r); err != nil {
			return err
		}
		source = "import:" + filepath.Base(path)
	case len(args) == 1 && args[0] == "demo" && c.String("app.env") == "local":
		if analyst, e = demo(ctx, c, pool, r); e != nil {
			return e
		}
	default:
		return errUsage
	}
	if e = r.ValidateAll(); e != nil {
		return e
	}
	ctx = authctx.With(ctx, authctx.Principal{Kind: "system:cli"})
	trips := trip.New(c, pool)
	out, e := trips.Server.Import(ctx, r, source)
	if e != nil {
		return e
	}
	if analyst != (xid.ID{}) {
		if len(out.Outcomes) == 0 {
			return errors.New("пустой результат импорта")
		}
		for _, v := range out.Outcomes {
			if v.Result != pb.ItemResult_ITEM_RESULT_CREATED {
				return fmt.Errorf("не удалось создать демо-рейc %s: %s", v.EventId, v.Result)
			}
		}
		if c.String("s3.access_key") != "" {
			ctx = authctx.With(ctx, authctx.Principal{Kind: "user", Role: "analyst", ID: analyst})
			if e = demoRegulations(ctx, c, pool, trips, out.Outcomes[0].ObjectId); e != nil {
				return e
			}
		} else {
			fmt.Fprintln(os.Stderr, "S3 отключён, демо-регламенты пропущены")
		}
	}
	data, e := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(out)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintln(os.Stdout, string(data))
	return e
}

func demo(ctx context.Context, c config.Config, pool *pgxpool.Pool, r *pb.PublishTripPlansRequest) (xid.ID, error) {
	var analyst xid.ID
	pwd, e := readPassword()
	if e != nil {
		return analyst, e
	}
	service := identity.New(c, pool).Service
	e = service.Tx.WithinTx(ctx, func(ctx context.Context) error {
		for _, cmd := range []app.AdminCommand{
			{Action: "create-desk", Code: "DEMO", Name: "Демонстрационный участок"},
			{Action: "create-user", Login: "demo.dispatcher", Name: "Диспетчер", Role: "dispatcher", Desks: []string{"DEMO"}, Zone: c.String("app.default_time_zone")},
			{Action: "create-user", Login: "demo.analyst", Name: "Аналитик", Role: "analyst", Zone: c.String("app.default_time_zone")},
		} {
			id, err := service.Admin(ctx, cmd, pwd)
			if err != nil {
				return errors.New("не удалось создать демо-пользователей, проверьте пароль и наличие записей DEMO")
			}
			if cmd.Role == "analyst" {
				analyst, err = xid.Parse(id)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	if e != nil {
		return analyst, e
	}
	now := clock.System{}.Now()
	for i := range 200 {
		id := fmt.Sprintf("DEMO-%03d", i)
		p := &pb.TmsTripPlan{EventId: id, ExternalTripId: id, Revision: 1, DeskCode: "DEMO", Status: "in_progress", CustomerName: "Демо", SupplierName: "Перевозчик", GpsProvider: "Демо", Origin: &pb.TmsLocation{Name: "Склад", Lat: 55.75, Lon: 37.62}, DistanceKm: 150, TripStart: now.Add(-time.Hour).Format(time.RFC3339)}
		for j := int32(1); j <= 5; j++ {
			code := fmt.Sprintf("R-%d", j)
			p.Visits = append(p.Visits, &pb.TmsVisit{ExternalVisitId: code, Sequence: j, Recipient: &pb.TmsRecipient{Code: code, Name: "Получатель " + code, ReceptionPointCode: "P-" + code}, Location: &pb.TmsLocation{Name: "Точка " + code, Lat: 55.75 + float64(j)/10, Lon: 37.62}, PlannedArrival: now.Add(time.Duration(j) * time.Hour).Format(time.RFC3339)})
		}
		r.Plans = append(r.Plans, p)
	}
	return analyst, nil
}

func demoRegulations(ctx context.Context, c config.Config, pool *pgxpool.Pool, trips trip.Module, id string) error {
	t, e := trips.Read(ctx, id)
	if e != nil {
		return e
	}
	reg := regulation.New(c, pool, trips.Store)
	if reg.Err != nil {
		return reg.Err
	}
	svc := reg.Server.Service
	for _, v := range t.Visits {
		title := "Приёмка у получателя " + v.Code
		doc, err := svc.Create(ctx, domain.Document{Title: title, Recipient: v.Recipient, Type: "Приёмка"})
		if err != nil {
			return err
		}
		content := "# " + title + "\n\nДемонстрационный регламент. При риске опоздания сообщите получателю номер рейса и запросите новое окно приёмки. Меняйте время только после подтверждения слота."
		_, err = svc.Upload(ctx, domain.Version{Doc: doc.ID, Label: "Демо 1", File: "demo.md", Format: "markdown", From: t.Started.UTC().Truncate(24 * time.Hour)}, []byte(content))
		if err != nil {
			return err
		}
	}
	return nil
}
