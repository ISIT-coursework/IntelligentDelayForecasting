package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	access "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/access/v1"
	adv "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/decision/v1"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type cursor struct {
	Key time.Time `json:"k"`
	ID  string    `json:"id"`
}

func filter(p *common.PageRequest, situation, tripID string) (app.Filter, error) {
	f := app.Filter{Situation: situation, Trip: tripID, Size: int(p.GetPageSize())}
	if f.Size == 0 {
		f.Size = 50
	}
	if token := p.GetPageToken(); token != "" {
		var c cursor
		b, e := base64.RawURLEncoding.DecodeString(token)
		err := json.Unmarshal(b, &c)
		_, invalid := xid.Parse(c.ID)
		if e != nil || err != nil || invalid != nil || c.Key.IsZero() {
			return f, apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")
		}
		f.Before = c.Key
		f.ID = c.ID
	}
	return f, nil
}

func next(at time.Time, id string) *common.PageResponse {
	b, _ := json.Marshal(cursor{at, id})
	return &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString(b)}
}

func (s Server) ListDecisions(ctx context.Context, r *pb.ListDecisionsRequest) (*pb.ListDecisionsResponse, error) {
	f, e := filter(r.Page, r.SituationId, r.TripId)
	if e != nil {
		return nil, e
	}
	ids, e := s.Service.DB.Lists(ctx, f, false)
	if e != nil {
		return nil, e
	}
	out := &pb.ListDecisionsResponse{}
	for i, id := range ids {
		if i == f.Size {
			v := out.Decisions[i-1]
			out.Page = next(v.DecidedAt.AsTime(), v.Id)
			break
		}
		v, err := s.Service.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		out.Decisions = append(out.Decisions, decision(v.Decision))
	}
	return out, nil
}

func (s Server) ListOperations(ctx context.Context, r *pb.ListOperationsRequest) (*pb.ListOperationsResponse, error) {
	f, e := filter(r.Page, r.SituationId, r.TripId)
	if e != nil {
		return nil, e
	}
	for _, v := range r.States {
		f.States = append(f.States, strings.ToLower(strings.TrimPrefix(v.String(), "OPERATION_STATE_")))
	}
	ids, e := s.Service.DB.Lists(ctx, f, true)
	if e != nil {
		return nil, e
	}
	out := &pb.ListOperationsResponse{}
	for i, id := range ids {
		if i == f.Size {
			v := out.Operations[i-1]
			out.Page = next(v.CreatedAt.AsTime(), v.Id)
			break
		}
		v, err := s.Service.Operation(ctx, id)
		if err != nil {
			return nil, err
		}
		out.Operations = append(out.Operations, operation(&v))
	}
	return out, nil
}

func (s Server) GetDecisionTrace(ctx context.Context, r *pb.GetDecisionTraceRequest) (*pb.GetDecisionTraceResponse, error) {
	v, e := s.Service.Get(ctx, r.DecisionId)
	if e != nil {
		return nil, e
	}
	d := v.Decision
	out := &pb.GetDecisionTraceResponse{Decision: decision(d), Operation: operation(v.Operation)}
	if d.Recommendation != "" {
		rec, err := s.Advisory.GetRecommendation(ctx, &adv.GetRecommendationRequest{RecommendationId: d.Recommendation})
		if err != nil {
			return nil, err
		}
		out.Recommendation = rec.Recommendation
	}
	plan, e := s.Trips.GetPlanVersion(ctx, &trip.GetPlanVersionRequest{TripId: d.Trip, Version: d.Plan})
	if e != nil {
		return nil, e
	}
	out.PlanVersion = plan.PlanVersion
	if out.Recommendation == nil || out.Recommendation.PredictionId != "" {
		out.Prediction, e = s.Forecast.At(ctx, d.Visit, d.At, out.Recommendation.GetPredictionId())
		if e != nil {
			return nil, e
		}
	}
	if out.Prediction != nil {
		snap, err := s.Trips.GetSnapshot(ctx, &trip.GetSnapshotRequest{SnapshotId: out.Prediction.SnapshotId})
		if err != nil {
			return nil, err
		}
		out.Snapshot = snap.Snapshot
	}
	entries, e := s.Service.DB.Audit(ctx, d)
	if e != nil {
		return nil, e
	}
	for _, a := range entries {
		out.Audit = append(out.Audit, &pb.AuditEntry{Id: a.ID, Action: a.Action, ObjectType: a.Object, ObjectId: a.Target, Actor: &common.Actor{Id: a.Actor, Role: access.Role(access.Role_value["ROLE_"+strings.ToUpper(a.Role)])}, At: stamp(&a.At), Summary: a.Summary})
	}
	return out, nil
}
