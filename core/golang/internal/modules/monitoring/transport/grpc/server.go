package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	adv "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	dec "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/decision/v1"
	fc "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/forecast/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/monitoring/v1"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/runner"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Trips interface {
	GetTrip(context.Context, *trip.GetTripRequest) (*trip.GetTripResponse, error)
}
type Forecast interface {
	GetTripForecast(context.Context, *fc.GetTripForecastRequest) (*fc.GetTripForecastResponse, error)
}
type Server struct {
	Advisory interface {
		ListRecommendations(context.Context, *adv.ListRecommendationsRequest) (*adv.ListRecommendationsResponse, error)
	}
	Decisions interface {
		ListDecisions(context.Context, *dec.ListDecisionsRequest) (*dec.ListDecisionsResponse, error)
		ListOperations(context.Context, *dec.ListOperationsRequest) (*dec.ListOperationsResponse, error)
	}

	pb.UnimplementedSituationServiceServer
	Service  app.Service
	Trips    Trips
	Forecast Forecast
}

func dto(v domain.Situation) *pb.Situation {
	x := &pb.Situation{Id: v.ID, TripId: v.Trip, VisitId: v.Visit, ExternalTripId: v.External, VisitSequence: v.Seq, DeskId: v.Desk, Recipient: &common.RecipientRef{Id: v.Recipient, Code: v.Code, Name: v.Name}, Status: pb.SituationStatus(pb.SituationStatus_value["SITUATION_STATUS_"+strings.ToUpper(v.Status)]), PriorityScore: v.Score, PriorityLevel: pb.PriorityLevel(pb.PriorityLevel_value["PRIORITY_LEVEL_"+strings.ToUpper(v.Level)]), DelayProbability: v.Probability, ModelVersion: v.Model, PlannedArrival: &common.SourceTime{Utc: timestamppb.New(v.Arrival), TimeZone: v.Zone, SourceValue: v.Arrival.Format(time.RFC3339)}, Freshness: &common.DataFreshness{Stale: v.Stale, LastReceivedAt: timestamppb.New(v.Received)}, OpenedAt: timestamppb.New(v.Opened), UpdatedAt: timestamppb.New(v.Updated)}
	if v.Closed != nil {
		x.ClosedAt = timestamppb.New(*v.Closed)
	}
	for _, r := range v.Reasons {
		x.Reasons = append(x.Reasons, &pb.PriorityReason{Code: r.Code, Message: r.Message, Weight: r.Weight})
	}
	return x
}

func (s Server) ListSituations(ctx context.Context, r *pb.ListSituationsRequest) (*pb.ListSituationsResponse, error) {
	f := app.Filter{Desk: r.DeskId, Trip: r.TripId, Recipient: r.RecipientId, Min: int(r.MinPriority), Size: int(r.Page.GetPageSize())}
	if f.Size == 0 {
		f.Size = 50
	}
	for _, status := range r.Statuses {
		f.Statuses = append(f.Statuses, strings.ToLower(strings.TrimPrefix(status.String(), "SITUATION_STATUS_")))
	}
	if token := r.Page.GetPageToken(); token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		err := json.Unmarshal(b, &f.Key)
		_, invalid := xid.Parse(f.ID)
		if e != nil || err != nil || invalid != nil || f.Arrival.IsZero() || f.Score < 0 {
			return nil, apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")
		}
	}
	list, e := s.Service.List(ctx, f)
	if e != nil {
		return nil, e
	}
	out := &pb.ListSituationsResponse{}
	for i, v := range list {
		if i == f.Size {
			p := list[i-1]
			b, err := json.Marshal(app.Key{ID: p.ID, Arrival: p.Arrival, Score: p.Score})
			if err != nil {
				return nil, err
			}
			out.Page = &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString(b)}
			break
		}
		out.Situations = append(out.Situations, dto(v))
	}
	return out, nil
}

func (s Server) GetSituationCard(ctx context.Context, r *pb.GetSituationCardRequest) (*pb.GetSituationCardResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	v, e := s.Service.Get(ctx, r.SituationId)
	if e != nil {
		return nil, e
	}
	out := &pb.GetSituationCardResponse{Situation: dto(v)}
	g := runner.New(ctx)
	g.Go(func(ctx context.Context) error {
		t, err := s.Trips.GetTrip(ctx, &trip.GetTripRequest{TripId: v.Trip})
		if err != nil {
			return err
		}
		out.Trip = t.Trip
		out.LastPosition = t.LastPosition
		for _, x := range t.Visits {
			if x.Id == v.Visit {
				out.Visit = x
				break
			}
		}
		return nil
	})
	g.Go(func(ctx context.Context) error {
		f, err := s.Forecast.GetTripForecast(ctx, &fc.GetTripForecastRequest{TripId: v.Trip})
		if err != nil {
			logger.From(ctx).WarnContext(ctx, "Прогноз недоступен")
			return nil //nolint:nilerr // Карточка доступна при отказе прогноза.
		}
		out.TripAssessment = f.Assessment
		for _, x := range f.Visits {
			if x.VisitId == v.Visit {
				out.Forecast = x
				break
			}
		}
		return nil
	})
	if s.Advisory != nil {
		g.Go(func(ctx context.Context) error {
			list, err := s.Advisory.ListRecommendations(ctx, &adv.ListRecommendationsRequest{SituationId: v.ID, Page: &common.PageRequest{PageSize: 1}})
			if err == nil && len(list.Recommendations) > 0 {
				out.LatestRecommendation = list.Recommendations[0]
			}
			return nil
		})
	}
	if s.Decisions != nil {
		g.Go(func(ctx context.Context) error {
			ds, err := s.Decisions.ListDecisions(ctx, &dec.ListDecisionsRequest{SituationId: v.ID})
			if err == nil {
				out.Decisions = ds.Decisions
			}
			ops, err := s.Decisions.ListOperations(ctx, &dec.ListOperationsRequest{SituationId: v.ID})
			if err == nil {
				out.Operations = ops.Operations
			}
			return nil
		})
	}
	if e = g.Wait(); e != nil {
		return nil, e
	}
	return out, nil
}
