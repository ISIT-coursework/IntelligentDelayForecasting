package trip

import (
	"context"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

func project(id string, version int64, p domain.Plan, last *domain.Position) facade.Trip {
	t := facade.Trip{ID: id, External: p.External, Version: version, Revision: p.Revision, Customer: p.Customer, Supplier: p.Supplier, Provider: p.Provider, Origin: p.Origin.Name, Start: p.Start.Raw, Started: p.Start.UTC, Distance: p.Distance, Status: p.Status}
	if last != nil {
		t.Observed = &last.Observed.UTC
		t.Lat = last.Lat
		t.Lon = last.Lon
	}
	for _, v := range p.Visits {
		x := facade.Visit{ID: v.ID, External: v.External, Status: v.Status, Sequence: v.Seq, Recipient: v.Recipient.ID, Point: v.Recipient.Point, Code: v.Recipient.Code, Name: v.Recipient.Name, Zone: v.Location.Zone, Location: v.Location.Name, Lat: v.Location.Lat, Lon: v.Location.Lon, Planned: v.Arrival.UTC, Arrival: v.Arrival.Raw}
		if v.Slot != nil {
			x.Slot = v.Slot.External
		}
		t.Visits = append(t.Visits, x)
	}
	return t
}

func (m Module) Read(ctx context.Context, id string) (facade.Trip, error) {
	v, e := m.Server.Service.Get(ctx, id)
	if e != nil {
		return facade.Trip{}, e
	}
	t := project(id, v.Version, v.Plan, v.Last)
	t.Desk = v.DeskID
	t.Received = v.Received
	t.Stale = v.Stale
	t.HasSnapshot, e = m.Store.HasSnapshot(ctx, id)
	return t, e
}

func (m Module) Snapshot(ctx context.Context, id string) (facade.Trip, error) {
	v, e := m.Store.Snapshot(ctx, id)
	if e != nil {
		return facade.Trip{}, e
	}
	t := project(v.TripID, v.Version, v.Plan, v.Position)
	t.AsOf = v.At
	t.Snapshot = v.ID
	return t, nil
}

func (m Module) Manual(ctx context.Context, id string) (facade.Trip, error) {
	var result facade.Trip
	e := m.Server.Service.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := m.Store.Lock(ctx, id); err != nil {
			return err
		}
		t, err := m.Read(ctx, id)
		if err != nil {
			return err
		}
		pending := false
		for _, v := range t.Visits {
			pending = pending || v.Status == "pending"
		}
		if !pending || t.Status == "cancelled" || t.Status == "completed" {
			return apperr.New(apperr.KindPrecondition, "forecast_not_applicable", "Нет ожидаемых посещений")
		}
		sid, _, err := m.Store.SaveSnapshot(ctx, id, "manual", authctx.ClientFrom(ctx).RequestID, m.Server.Service.Clock.Now())
		if err != nil {
			return err
		}
		result, err = m.Snapshot(ctx, sid)
		return err
	})
	return result, e
}

func (m Module) ForMonitoring(ctx context.Context, id string) (facade.Trip, error) {
	v, e := m.Store.Trip(ctx, id)
	if e != nil {
		return facade.Trip{}, e
	}
	t := project(id, v.Version, v.Plan, v.Last)
	t.Desk = v.DeskID
	t.Received = v.Received
	t.Stale = m.Server.Service.Clock.Now().Sub(v.Received) > m.Server.Service.StaleAfter
	return t, nil
}

func (m Module) Active(ctx context.Context, after string) ([]string, error) {
	return m.Store.Active(ctx, after)
}

func (m Module) ForDecision(ctx context.Context, id string) (facade.Trip, error) {
	if e := m.Store.Lock(ctx, id); e != nil {
		return facade.Trip{}, e
	}
	return m.Read(ctx, id)
}
