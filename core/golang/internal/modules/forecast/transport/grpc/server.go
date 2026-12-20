package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/forecast/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Server struct {
	pb.UnimplementedForecastServiceServer
	Service app.Service
}

func prediction(p *domain.Prediction) *pb.Prediction {
	if p == nil {
		return nil
	}
	return &pb.Prediction{Id: p.ID, TripId: p.Trip, VisitId: p.Visit, SnapshotId: p.Snapshot, PlanVersion: p.Version, RequestId: p.Request, Status: pb.PredictionStatus(pb.PredictionStatus_value["PREDICTION_STATUS_"+strings.ToUpper(p.Status)]), Event: &pb.EventDefinition{Code: p.Event, Description: "Прибытие позже планового времени"}, DelayProbability: p.Probability, RiskThreshold: p.Threshold, AboveThreshold: p.Above, ModelVersion: p.Model, ModelSha256: p.SHA, FeatureSetVersion: p.FeatureSet, ProducedAt: timestamppb.New(p.Produced), AcceptedAt: timestamppb.New(p.Accepted)}
}

var reasons = map[string]string{"no_snapshot_yet": "Пока нет снимка рейса", "visit_completed": "Посещение завершено", "trip_cancelled": "Рейс отменён", "visit_cancelled": "Посещение отменено", "no_telemetry": "Нет телеметрии", "planned_time_passed": "Плановое время прошло", "prediction_service_unavailable": "Сервис прогноза недоступен", "prediction_request_expired": "Истекло время ожидания", "prediction_input_invalid": "Модель отклонила данные", "prediction_rejected_invalid": "Ответ модели не прошёл проверку"} // #nosec G101 -- Тексты статусов прогноза для интерфейса.

func (s Server) GetTripForecast(ctx context.Context, r *pb.GetTripForecastRequest) (*pb.GetTripForecastResponse, error) {
	v, e := s.Service.Get(ctx, r.TripId)
	if e != nil {
		return nil, e
	}
	a := &pb.TripAssessment{TripId: r.TripId, Method: v.Method, PendingVisits: v.Pending, CoveredVisits: v.Covered, Status: pb.TripAssessmentStatus(pb.TripAssessmentStatus_value["TRIP_ASSESSMENT_STATUS_"+strings.ToUpper(v.Status)])}
	if v.Status == "available" {
		a.Value = v.Value
		a.Event = &pb.EventDefinition{Code: "max_visit_delay_probability", Description: "Наибольшая вероятность задержки среди оставшихся посещений"}
	}
	out := &pb.GetTripForecastResponse{Assessment: a}
	for _, x := range v.Visits {
		out.Visits = append(out.Visits, &pb.VisitForecast{VisitId: x.Visit, Availability: pb.ForecastAvailability(pb.ForecastAvailability_value["FORECAST_AVAILABILITY_"+strings.ToUpper(x.Availability)]), Prediction: prediction(x.Prediction), ReasonCode: x.Reason, ReasonMessage: reasons[x.Reason]})
	}
	return out, nil
}

func (s Server) RefreshTripForecast(ctx context.Context, r *pb.RefreshTripForecastRequest) (*pb.RefreshTripForecastResponse, error) {
	id, n, e := s.Service.Refresh(ctx, r.TripId)
	if e != nil {
		return nil, e
	}
	return &pb.RefreshTripForecastResponse{SnapshotId: id, RequestedVisits: n}, nil
}

type cursor struct {
	At time.Time `json:"k"`
	ID string    `json:"id"`
}

func (s Server) ListVisitPredictions(ctx context.Context, r *pb.ListVisitPredictionsRequest) (*pb.ListVisitPredictionsResponse, error) {
	var c cursor
	size := int(r.Page.GetPageSize())
	if size == 0 {
		size = 50
	}
	if token := r.Page.GetPageToken(); token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		err := json.Unmarshal(b, &c)
		_, invalid := xid.Parse(c.ID)
		if e != nil || err != nil || invalid != nil || c.At.IsZero() {
			return nil, apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")
		}
	}
	list, e := s.Service.History(ctx, r.TripId, r.VisitId, c.At, c.ID, size)
	if e != nil {
		return nil, e
	}
	out := &pb.ListVisitPredictionsResponse{}
	for i, v := range list {
		if i == size {
			prev := list[i-1]
			b, err := json.Marshal(cursor{prev.Accepted, prev.ID})
			if err != nil {
				return nil, err
			}
			out.Page = &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString(b)}
			break
		}
		out.Predictions = append(out.Predictions, prediction(&v))
	}
	return out, nil
}

func (s Server) At(ctx context.Context, visit string, at time.Time, predictionID string) (*pb.Prediction, error) {
	v, e := s.Service.DB.At(ctx, visit, at, predictionID)
	return prediction(v), e
}
