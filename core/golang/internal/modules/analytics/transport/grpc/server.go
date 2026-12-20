package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/analytics/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/analytics/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

type Server struct {
	pb.UnimplementedAnalyticsServiceServer
	DB        app.Reports
	Days      int
	Threshold float64
}

func day(d *date.Date) time.Time {
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if d.GetYear() < 1 || d.GetYear() > 9999 || t.Month() != time.Month(d.GetMonth()) || t.Day() != int(d.GetDay()) {
		return time.Time{}
	}
	return t
}

func (s Server) start(ctx context.Context, p *pb.Period, recipient, desk, report string) (app.Filter, *pb.ReplicaFreshness, error) {
	f := app.Filter{From: day(p.GetFrom()), To: day(p.GetTo()), Recipient: recipient, Desk: desk}
	if e := f.Validate(s.Days); e != nil {
		return f, nil, e
	}
	at, e := s.DB.Freshness(ctx, report)
	if e != nil {
		return f, nil, app.Unavailable(e)
	}
	return f, &pb.ReplicaFreshness{DataAsOf: timestamppb.New(at), LagSeconds: max(0, int64(time.Since(at).Seconds()))}, nil
}

func ratio(a float64, b int64) float64 {
	if b == 0 {
		return 0
	}
	return a / float64(b)
}

func (s Server) GetDelayOverview(ctx context.Context, r *pb.GetDelayOverviewRequest) (*pb.GetDelayOverviewResponse, error) {
	f, rep, e := s.start(ctx, r.Period, r.RecipientId, r.DeskId, "overview")
	if e != nil {
		return nil, e
	}
	v, e := s.DB.Overview(ctx, f)
	if e != nil {
		return nil, app.Unavailable(e)
	}
	return &pb.GetDelayOverviewResponse{Replica: rep, Overview: &pb.DelayOverview{Trips: v.Trips, Visits: v.Visits, VisitsWithArrivalFact: v.Arrived, DelayedVisits: v.Delayed, DelayRate: ratio(float64(v.Delayed), v.Arrived), Predictions: v.Predictions, PredictionsAboveThreshold: v.Above, MeanDelayProbability: v.Mean, Recommendations: v.Recommendations, Decisions: v.Decisions, DecisionsByKind: v.Kinds, OperationsByState: v.States}}, nil
}

func (s Server) GetPredictionQuality(ctx context.Context, r *pb.GetPredictionQualityRequest) (*pb.GetPredictionQualityResponse, error) {
	f, rep, e := s.start(ctx, r.Period, r.RecipientId, r.DeskId, "quality")
	if e != nil {
		return nil, e
	}
	t := r.Threshold
	if t == 0 {
		t = s.Threshold
	}
	if math.IsNaN(t) || t < 0 || t > 1 {
		return nil, apperr.New(apperr.KindInvalid, "threshold_invalid", "Некорректный порог")
	}
	list, e := s.DB.Quality(ctx, f, r.ModelVersion, t)
	if e != nil {
		return nil, app.Unavailable(e)
	}
	out := &pb.GetPredictionQualityResponse{Threshold: t, Replica: rep}
	for _, v := range list {
		m := &pb.ModelQuality{ModelVersion: v.Version}
		for i, b := range v.Bins {
			m.Samples += b.Count
			m.Positives += b.Positives
			m.TruePositives += b.TP
			m.FalsePositives += b.FP
			m.BrierScore += b.Loss
			m.Calibration = append(m.Calibration, &pb.CalibrationBin{Lower: float64(i) / 10, Upper: float64(i+1) / 10, Count: b.Count, MeanPredicted: ratio(b.Sum, b.Count), ObservedRate: ratio(float64(b.Positives), b.Count)})
		}
		m.BrierScore = ratio(m.BrierScore, m.Samples)
		m.FalseNegatives = m.Positives - m.TruePositives
		m.TrueNegatives = m.Samples - m.Positives - m.FalsePositives
		out.Models = append(out.Models, m)
	}
	return out, nil
}

func (s Server) ListVisitRecords(ctx context.Context, r *pb.ListVisitRecordsRequest) (*pb.ListVisitRecordsResponse, error) {
	f, rep, e := s.start(ctx, r.Period, r.RecipientId, r.DeskId, "records")
	if e != nil {
		return nil, e
	}
	var cur app.Cursor
	if token := r.Page.GetPageToken(); token != "" {
		b, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || json.Unmarshal(b, &cur) != nil || cur.Filter != f || uuid.Validate(cur.ID) != nil || cur.At.Before(f.From) || !cur.At.Before(f.To.AddDate(0, 0, 1)) {
			return nil, apperr.New(apperr.KindInvalid, "page_token_invalid", "Некорректный курсор")
		}
	}
	n := int(r.Page.GetPageSize())
	if n <= 0 || n > 200 {
		n = 50
	}
	list, e := s.DB.Records(ctx, f, cur, n+1)
	if e != nil {
		return nil, app.Unavailable(e)
	}
	out := &pb.ListVisitRecordsResponse{Replica: rep, Page: &common.PageResponse{}}
	if len(list) > n {
		last := list[n-1]
		b, err := json.Marshal(app.Cursor{At: last.Planned.UTC(), ID: last.Visit, Filter: f})
		if err != nil {
			return nil, err
		}
		out.Page.NextPageToken = base64.RawURLEncoding.EncodeToString(b)
		list = list[:n]
	}
	for _, v := range list {
		x := &pb.VisitRecord{TripId: v.Trip, ExternalTripId: v.External, VisitId: v.Visit, Sequence: v.Sequence, RecipientCode: v.Code, PlannedArrival: timestamppb.New(v.Planned), LastDelayProbability: v.Probability, LastModelVersion: v.Version, Decisions: v.Decisions, LastOperationState: v.State}
		if v.Actual != nil {
			x.ActualArrival = timestamppb.New(*v.Actual)
			late := v.Actual.After(v.Planned)
			x.Delayed = &late
		}
		out.Records = append(out.Records, x)
	}
	return out, nil
}
