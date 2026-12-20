package grpc

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/integration/v1"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
)

type Server struct {
	trip.UnimplementedTripServiceServer
	pb.UnimplementedTmsIntegrationServiceServer
	pb.UnimplementedTelematicsIntegrationServiceServer
	Service app.Service
	Zone    string
}

func (s Server) location(l *pb.TmsLocation) domain.Location {
	return domain.Location{Name: l.GetName(), Lat: l.GetLat(), Lon: l.GetLon(), Zone: cmp.Or(l.GetTimeZone(), s.Zone)}
}

func window(w *pb.TmsWindow) *domain.Window {
	if w == nil {
		return nil
	}
	start, e := time.Parse(time.RFC3339Nano, w.Start)
	end, e2 := time.Parse(time.RFC3339Nano, w.End)
	if e != nil || e2 != nil {
		return &domain.Window{}
	}
	return &domain.Window{Start: start.UTC(), End: end.UTC()}
}

func (s Server) plan(v *pb.TmsTripPlan) *domain.Plan {
	p := &domain.Plan{Desk: v.DeskCode, Event: v.EventId, External: v.ExternalTripId, Revision: v.Revision, Customer: v.CustomerName, Supplier: v.SupplierName, Provider: v.GpsProvider, Status: v.Status, Origin: s.location(v.Origin), Distance: v.DistanceKm}
	p.Start = domain.Instant{Zone: p.Origin.Zone, Raw: v.TripStart}
	for _, x := range v.Visits {
		loc := s.location(x.Location)
		r := x.Recipient
		visit := domain.Visit{External: x.ExternalVisitId, Seq: x.Sequence, Recipient: domain.Recipient{Code: r.Code, Name: r.Name, Point: r.ReceptionPointCode}, Location: loc, Window: window(x.ReceptionWindow), Arrival: domain.Instant{Zone: loc.Zone, Raw: x.PlannedArrival}}
		if x.Slot != nil && x.Slot.Window != nil {
			visit.Slot = &domain.Slot{External: x.Slot.ExternalSlotId, Window: *window(x.Slot.Window)}
		}
		p.Visits = append(p.Visits, visit)
	}
	return p
}

func (s Server) batch(ctx context.Context, items []app.Item, at time.Time) ([]*pb.ItemOutcome, error) {
	out := make([]*pb.ItemOutcome, len(items))
	buckets := make([][]int, 8)
	groups := map[string]int{}
	for i, item := range items {
		index, found := groups[item.External]
		if !found {
			index = len(groups) % len(buckets)
			groups[item.External] = index
		}
		buckets[index] = append(buckets[index], i)
	}
	g := runner.New(ctx)
	for _, indexes := range buckets {
		if len(indexes) == 0 {
			continue
		}
		g.Go(func(ctx context.Context) error {
			// Для одного рейса сначала принимаем наиболее свежую координату пакета.
			if items[indexes[0]].Position != nil {
				slices.SortStableFunc(indexes, func(i, j int) int { return items[j].Position.Observed.UTC.Compare(items[i].Position.Observed.UTC) })
			}
			for _, idx := range indexes {
				v := items[idx]
				r, e := s.Service.Ingest(ctx, v, at)
				if e != nil {
					return e
				}
				if idx < 0 || idx > 5000 {
					return context.Canceled
				}
				o := &pb.ItemOutcome{Index: int32(idx), EventId: v.Event, ObjectId: r.Object, Result: pb.ItemResult(pb.ItemResult_value["ITEM_RESULT_"+strings.ToUpper(r.Result)])}
				if r.Code != "" {
					o.Errors = []*pb.ItemError{{ErrorClass: "invalid_input", Code: r.Code, Message: "Проверьте данные элемента"}}
				}
				out[idx] = o
			}
			return nil
		})
	}
	return out, g.Wait()
}

func (s Server) PublishTripPlans(ctx context.Context, r *pb.PublishTripPlansRequest) (*pb.PublishTripPlansResponse, error) {
	return s.Import(ctx, r, "tms")
}

func (s Server) Import(ctx context.Context, r *pb.PublishTripPlansRequest, source string) (*pb.PublishTripPlansResponse, error) {
	at := s.Service.Clock.Now()
	items := make([]app.Item, len(r.Plans))
	for i, v := range r.Plans {
		items[i] = app.Item{Kind: "trip_plan", Source: source, External: v.ExternalTripId, Event: v.EventId, Plan: s.plan(v)}
	}
	out, e := s.batch(ctx, items, at)
	return &pb.PublishTripPlansResponse{Outcomes: out, ReceivedAt: timestamppb.New(at)}, e
}

func (s Server) PublishVisitEvents(ctx context.Context, r *pb.PublishVisitEventsRequest) (*pb.PublishVisitEventsResponse, error) {
	at := s.Service.Clock.Now()
	items := make([]app.Item, len(r.Events))
	for i, v := range r.Events {
		items[i] = app.Item{Kind: "visit_event", Source: "tms", External: v.ExternalTripId, Visit: v.ExternalVisitId, Event: v.EventId, Fact: &domain.Fact{Type: strings.ToLower(strings.TrimPrefix(v.Type.String(), "TMS_VISIT_EVENT_TYPE_")), At: domain.Instant{Raw: v.OccurredAt, Zone: s.Zone}}}
	}
	out, e := s.batch(ctx, items, at)
	return &pb.PublishVisitEventsResponse{Outcomes: out, ReceivedAt: timestamppb.New(at)}, e
}

func (s Server) PublishPositions(ctx context.Context, r *pb.PublishPositionsRequest) (*pb.PublishPositionsResponse, error) {
	at := s.Service.Clock.Now()
	items := make([]app.Item, len(r.Positions))
	for i, v := range r.Positions {
		p := &domain.Position{Provider: v.Provider, Lat: v.Lat, Lon: v.Lon, Observed: domain.Instant{Raw: v.ObservedAt}}
		p.Observed.Parse()
		items[i] = app.Item{Kind: "position", Source: "telematics", External: v.ExternalTripId, Event: v.EventId, Position: p}
	}
	out, e := s.batch(ctx, items, at)
	if e != nil {
		return nil, e
	}
	resp := &pb.PublishPositionsResponse{ReceivedAt: timestamppb.New(at)}
	for _, v := range out {
		if v.Result == pb.ItemResult_ITEM_RESULT_CREATED {
			resp.Accepted++
		} else {
			resp.Outcomes = append(resp.Outcomes, v)
		}
	}
	return resp, nil
}
