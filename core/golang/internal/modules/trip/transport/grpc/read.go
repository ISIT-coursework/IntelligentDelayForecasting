package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func page(p *common.PageRequest) (app.Cursor, error) {
	var c app.Cursor
	if p.GetPageToken() != "" {
		b, e := base64.RawURLEncoding.DecodeString(p.PageToken)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Key == "" {
			return c, invalidPage
		}
		if _, e = xid.Parse(c.ID); e != nil {
			return c, invalidPage
		}
	}
	c.Size = int(p.GetPageSize())
	if c.Size == 0 {
		c.Size = 50
	}
	return c, nil
}

var invalidPage = apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")

func next(key, id string) *common.PageResponse {
	b, _ := json.Marshal(app.Cursor{Key: key, ID: id})
	return &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString(b)}
}

func instant(v domain.Instant) *common.SourceTime {
	return &common.SourceTime{Utc: timestamppb.New(v.UTC), TimeZone: v.Zone, SourceValue: v.Raw}
}

func location(l domain.Location) *pb.Location {
	return &pb.Location{Name: l.Name, TimeZone: l.Zone, Point: &common.GeoPoint{Lat: l.Lat, Lon: l.Lon}}
}

func position(p *domain.Position) *pb.Position {
	if p == nil {
		return nil
	}
	return &pb.Position{Point: &common.GeoPoint{Lat: p.Lat, Lon: p.Lon}, Provider: p.Provider, ObservedAt: instant(p.Observed), ReceivedAt: timestamppb.New(p.Received)}
}

func recipient(r domain.Recipient) *common.RecipientRef {
	return &common.RecipientRef{Id: r.ID, Code: r.Code, Name: r.Name}
}

func interval(w domain.Window) *common.TimeWindow {
	return &common.TimeWindow{Start: timestamppb.New(w.Start), End: timestamppb.New(w.End)}
}

func visits(id string, list []domain.Visit) []*pb.Visit {
	out := make([]*pb.Visit, 0, len(list))
	for _, x := range list {
		v := &pb.Visit{TripId: id, Id: x.ID, ExternalVisitId: x.External, Sequence: x.Seq, Recipient: recipient(x.Recipient), Location: location(x.Location), PlannedArrival: instant(x.Arrival), Status: pb.VisitStatus(pb.VisitStatus_value["VISIT_STATUS_"+strings.ToUpper(x.Status)]), Slot: &pb.ConfirmedSlot{Status: pb.SlotStatus_SLOT_STATUS_NONE}}
		if x.Window != nil {
			v.ReceptionWindow = interval(*x.Window)
		}
		if a := x.Slot; a != nil {
			v.Slot = &pb.ConfirmedSlot{Status: pb.SlotStatus_SLOT_STATUS_CONFIRMED, ExternalSlotId: a.External, Window: interval(a.Window), ConfirmedAt: timestamppb.New(a.Confirmed), TmsOperationId: a.Operation}
		}
		for _, f := range x.Facts {
			v.Facts = append(v.Facts, &pb.VisitFact{Id: f.ID, Type: pb.VisitFactType(pb.VisitFactType_value["VISIT_FACT_TYPE_"+strings.ToUpper(f.Type)]), OccurredAt: instant(f.At), ReceivedAt: timestamppb.New(f.Received)})
		}
		out = append(out, v)
	}
	return out
}

func tripDTO(t domain.Trip) *pb.Trip {
	p := t.Plan
	return &pb.Trip{Id: t.ID, ExternalTripId: p.External, DeskId: t.DeskID, CustomerName: p.Customer, SupplierName: p.Supplier, GpsProvider: p.Provider, Origin: location(p.Origin), DistanceKm: p.Distance, TripStart: instant(p.Start), CurrentPlanVersion: t.Version, Status: pb.TripStatus(pb.TripStatus_value["TRIP_STATUS_"+strings.ToUpper(p.Status)]), CreatedAt: timestamppb.New(t.Created), UpdatedAt: timestamppb.New(t.Updated), VisitCount: t.Count, Freshness: &common.DataFreshness{LastReceivedAt: timestamppb.New(t.Received), Stale: t.Stale}}
}

func (s Server) ListTrips(ctx context.Context, r *pb.ListTripsRequest) (*pb.ListTripsResponse, error) {
	c, e := page(r.Page)
	if e != nil {
		return nil, e
	}
	f := app.Filter{Cursor: c, Desk: r.DeskId, Prefix: r.ExternalTripIdPrefix, Recipient: r.RecipientId}
	for _, v := range r.Statuses {
		f.Statuses = append(f.Statuses, strings.ToLower(strings.TrimPrefix(v.String(), "TRIP_STATUS_")))
	}
	list, e := s.Service.Trips(ctx, f)
	if e != nil {
		return nil, e
	}
	out := &pb.ListTripsResponse{}
	for i, t := range list {
		if i == c.Size {
			prev := list[i-1]
			out.Page = next(prev.Updated.Format(time.RFC3339Nano), prev.ID)
			break
		}
		out.Trips = append(out.Trips, tripDTO(t))
	}
	return out, nil
}

func (s Server) GetTrip(ctx context.Context, r *pb.GetTripRequest) (*pb.GetTripResponse, error) {
	t, e := s.Service.Get(ctx, r.TripId)
	if e != nil {
		return nil, e
	}
	return &pb.GetTripResponse{Trip: tripDTO(t), Visits: visits(t.ID, t.Plan.Visits), LastPosition: position(t.Last)}, nil
}

func version(id string, v domain.Version) *pb.PlanVersion {
	return &pb.PlanVersion{TripId: id, Version: v.Number, ExternalRevision: v.Revision, Source: v.Source, SourceEventId: v.Event, ContentSha256: v.Hash, ReceivedAt: timestamppb.New(v.Received), Visits: visits(id, v.Visits)}
}

func (s Server) ListPlanVersions(ctx context.Context, r *pb.ListPlanVersionsRequest) (*pb.ListPlanVersionsResponse, error) {
	c, e := page(r.Page)
	if e != nil {
		return nil, e
	}
	list, e := s.Service.Versions(ctx, r.TripId, 0, c)
	if e != nil {
		return nil, e
	}
	out := &pb.ListPlanVersionsResponse{}
	for i, v := range list {
		if i == c.Size {
			out.Page = next(strconv.FormatInt(list[i-1].Number, 10), r.TripId)
			break
		}
		out.PlanVersions = append(out.PlanVersions, version(r.TripId, v))
	}
	return out, nil
}

func (s Server) GetPlanVersion(ctx context.Context, r *pb.GetPlanVersionRequest) (*pb.GetPlanVersionResponse, error) {
	list, e := s.Service.Versions(ctx, r.TripId, r.Version, app.Cursor{})
	if e != nil {
		return nil, e
	}
	if len(list) == 0 {
		return nil, apperr.New(apperr.KindNotFound, "plan_version_not_found", "Версия плана не найдена")
	}
	return &pb.GetPlanVersionResponse{PlanVersion: version(r.TripId, list[0])}, nil
}

func (s Server) ListPositions(ctx context.Context, r *pb.ListPositionsRequest) (*pb.ListPositionsResponse, error) {
	c, e := page(r.Page)
	if e != nil {
		return nil, e
	}
	list, e := s.Service.Positions(ctx, r.TripId, c)
	if e != nil {
		return nil, e
	}
	out := &pb.ListPositionsResponse{}
	for i, v := range list {
		if i == c.Size {
			out.Page = next(list[i-1].Observed.UTC.Format(time.RFC3339Nano), r.TripId)
			break
		}
		out.Positions = append(out.Positions, position(&v))
	}
	return out, nil
}

func (s Server) ListRecipients(ctx context.Context, r *pb.ListRecipientsRequest) (*pb.ListRecipientsResponse, error) {
	c, e := page(r.Page)
	if e != nil {
		return nil, e
	}
	list, e := s.Service.DB.Recipients(ctx, r.Query, c, app.Desks(ctx))
	if e != nil {
		return nil, e
	}
	out := &pb.ListRecipientsResponse{}
	for i, v := range list {
		if i == c.Size {
			out.Page = next(list[i-1].Code, list[i-1].ID)
			break
		}
		out.Recipients = append(out.Recipients, recipient(v))
	}
	return out, nil
}

func (s Server) GetSnapshot(ctx context.Context, r *pb.GetSnapshotRequest) (*pb.GetSnapshotResponse, error) {
	v, e := s.Service.Snapshot(ctx, r.SnapshotId)
	if e != nil {
		return nil, e
	}
	return &pb.GetSnapshotResponse{Snapshot: &pb.TripSnapshot{Id: v.ID, TripId: v.TripID, PlanVersion: v.Version, AsOf: timestamppb.New(v.At), CreatedAt: timestamppb.New(v.At), ContentSha256: v.Hash, Visits: visits(v.TripID, v.Plan.Visits), Position: position(v.Position), Reason: pb.SnapshotReason(pb.SnapshotReason_value["SNAPSHOT_REASON_"+strings.ToUpper(v.Reason)])}}, nil
}
