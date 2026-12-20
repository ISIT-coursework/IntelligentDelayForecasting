package grpc

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	access "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/access/v1"
	adv "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/decision/v1"
	fc "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/forecast/v1"
	integration "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/integration/v1"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
)

type Trips interface {
	GetPlanVersion(context.Context, *trip.GetPlanVersionRequest) (*trip.GetPlanVersionResponse, error)
	GetSnapshot(context.Context, *trip.GetSnapshotRequest) (*trip.GetSnapshotResponse, error)
}
type Forecast interface {
	At(context.Context, string, time.Time, string) (*fc.Prediction, error)
}
type Server struct {
	Advisory interface {
		GetRecommendation(context.Context, *adv.GetRecommendationRequest) (*adv.GetRecommendationResponse, error)
	}
	pb.UnimplementedDecisionServiceServer
	Service  app.Service
	Trips    Trips
	Forecast Forecast
}

func command(r *pb.RecordDecisionRequest) domain.Command {
	c := domain.Command{Situation: r.SituationId, Plan: r.PlanVersion, Kind: strings.ToLower(strings.TrimPrefix(r.Kind.String(), "DECISION_KIND_")), Recommendation: r.RecommendationId, Outcome: strings.ToLower(strings.TrimPrefix(r.RecommendationOutcome.String(), "RECOMMENDATION_OUTCOME_")), Rationale: r.Rationale, Citations: r.BasisCitationIds}
	for _, x := range r.GetPlanChange().GetChanges() {
		change := domain.Change{Visit: x.VisitId, Sequence: x.GetNewSequence(), Cancel: x.GetCancel()}
		if a := x.GetNewPlannedArrival(); a != nil {
			t := a.AsTime()
			change.Arrival = &t
		}
		c.Params.Changes = append(c.Params.Changes, change)
	}
	if x := r.GetReschedule(); x != nil {
		w := x.ProposedWindow
		start, end := w.GetStart().AsTime(), w.GetEnd().AsTime()
		c.Params = domain.Parameters{Start: &start, End: &end, Reason: x.ReasonCode, Comment: x.Comment}
	}
	return c
}

func decision(d domain.Decision) *pb.Decision {
	v := &pb.Decision{Id: d.ID, SituationId: d.Situation, TripId: d.Trip, VisitId: d.Visit, PlanVersion: d.Plan, Kind: pb.DecisionKind(pb.DecisionKind_value["DECISION_KIND_"+strings.ToUpper(d.Kind)]), RecommendationId: d.Recommendation, RecommendationOutcome: pb.RecommendationOutcome(pb.RecommendationOutcome_value["RECOMMENDATION_OUTCOME_"+strings.ToUpper(d.Outcome)]), Rationale: d.Rationale, BasisCitationIds: d.Citations, DecidedBy: &common.Actor{Id: d.Actor, Role: access.Role_ROLE_DISPATCHER}, DecidedAt: timestamppb.New(d.At), IdempotencyKey: d.Key, OperationId: d.Operation}
	if d.Kind == "plan_change" {
		p := &pb.PlanChangeParameters{}
		for _, a := range d.Params.Changes {
			x := &pb.VisitPlanChange{VisitId: a.Visit}
			switch {
			case a.Arrival != nil:
				x.Change = &pb.VisitPlanChange_NewPlannedArrival{NewPlannedArrival: stamp(a.Arrival)}
			case a.Sequence > 0:
				x.Change = &pb.VisitPlanChange_NewSequence{NewSequence: a.Sequence}
			default:
				x.Change = &pb.VisitPlanChange_Cancel{Cancel: true}
			}
			p.Changes = append(p.Changes, x)
		}
		v.Parameters = &pb.Decision_PlanChange{PlanChange: p}
	}
	if d.Kind == "reception_reschedule" {
		v.Parameters = &pb.Decision_Reschedule{Reschedule: &pb.RescheduleParameters{ProposedWindow: &common.TimeWindow{Start: stamp(d.Params.Start), End: stamp(d.Params.End)}, ReasonCode: d.Params.Reason, Comment: d.Params.Comment}}
	}
	return v
}

func stamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func state(v string) pb.OperationState {
	return pb.OperationState(pb.OperationState_value["OPERATION_STATE_"+strings.ToUpper(v)])
}

func operation(o *domain.Operation) *pb.TmsOperation {
	if o == nil {
		return nil
	}
	v := &pb.TmsOperation{Id: o.ID, DecisionId: o.Decision, SituationId: o.Situation, TripId: o.Trip, VisitId: o.Visit, Kind: pb.OperationKind(pb.OperationKind_value["OPERATION_KIND_"+strings.ToUpper(o.Kind)]), State: state(o.State), RequestId: o.Request, ExternalIdempotencyKey: o.Key, ExternalOperationId: o.External, SubmitAttempts: o.Attempts, ReconcileAttempts: o.Checks, ConfirmedSlotId: o.Slot, LastError: o.Error, NextAttemptAt: stamp(o.Next), CreatedAt: stamp(&o.Created), UpdatedAt: stamp(&o.Updated), CompletedAt: stamp(o.Completed)}
	if o.Start != nil {
		v.ConfirmedWindow = &common.TimeWindow{Start: stamp(o.Start), End: stamp(o.End)}
	}
	for _, t := range o.Transitions {
		v.Transitions = append(v.Transitions, &pb.OperationTransition{From: state(t.From), To: state(t.To), Source: pb.TransitionSource(pb.TransitionSource_value["TRANSITION_SOURCE_"+strings.ToUpper(t.Source)]), ReasonCode: t.Reason, Message: t.Message, At: stamp(&t.At)})
	}
	return v
}

func (s Server) RecordDecision(ctx context.Context, r *pb.RecordDecisionRequest) (*pb.RecordDecisionResponse, error) {
	v, e := s.Service.Record(ctx, r.IdempotencyKey, command(r))
	if e != nil {
		return nil, e
	}
	if !v.Replay {
		if e = grpc.SetHeader(ctx, metadata.Pairs("x-http-code", "201")); e != nil {
			return nil, e
		}
	}
	return &pb.RecordDecisionResponse{Decision: decision(v.Decision), Operation: operation(v.Operation), Replayed: v.Replay}, nil
}

func (s Server) GetDecision(ctx context.Context, r *pb.GetDecisionRequest) (*pb.GetDecisionResponse, error) {
	v, e := s.Service.Get(ctx, r.DecisionId)
	if e != nil {
		return nil, e
	}
	return &pb.GetDecisionResponse{Decision: decision(v.Decision), Operation: operation(v.Operation)}, nil
}

func (s Server) GetOperation(ctx context.Context, r *pb.GetOperationRequest) (*pb.GetOperationResponse, error) {
	v, e := s.Service.Operation(ctx, r.OperationId)
	if e != nil {
		return nil, e
	}
	return &pb.GetOperationResponse{Operation: operation(&v)}, nil
}

func (s Server) ReconcileOperation(ctx context.Context, r *pb.ReconcileOperationRequest) (*pb.ReconcileOperationResponse, error) {
	if e := s.Service.Reconcile(ctx, r.OperationId, true); e != nil {
		return nil, e
	}
	v, e := s.Service.Operation(ctx, r.OperationId)
	if e != nil {
		return nil, e
	}
	return &pb.ReconcileOperationResponse{Operation: operation(&v)}, nil
}

func (s Server) PublishOperationUpdates(ctx context.Context, r *integration.PublishOperationUpdatesRequest) (*integration.PublishOperationUpdatesResponse, error) {
	out := &integration.PublishOperationUpdatesResponse{ReceivedAt: timestamppb.New(s.Service.Clock.Now())}
	var index int32
	for _, x := range r.Updates {
		u := domain.Update{External: x.ExternalOperationId, Reason: x.ReasonCode, State: strings.ToLower(strings.TrimPrefix(x.Status.String(), "TMS_OPERATION_STATUS_"))}
		if u.State == "in_progress" {
			u.State = "pending"
		}
		if _, e := time.Parse(time.RFC3339Nano, x.OccurredAt); e != nil {
			u.Reason = "invalid_time_format"
		}
		if x.Slot != nil {
			w := x.Slot.Window
			start, e1 := time.Parse(time.RFC3339Nano, w.GetStart())
			end, e2 := time.Parse(time.RFC3339Nano, w.GetEnd())
			if e1 == nil && e2 == nil {
				u.Slot = x.Slot.ExternalSlotId
				u.Start = &start
				u.End = &end
			}
		}
		v, e := s.Service.Callback(ctx, x.EventId, x.RequestId, u)
		if e != nil {
			return nil, e
		}
		item := &integration.ItemOutcome{EventId: x.EventId, Index: index, Result: integration.ItemResult(integration.ItemResult_value["ITEM_RESULT_"+strings.ToUpper(v.Result)]), ObjectId: v.Object}
		if v.Code != "" {
			item.Errors = []*integration.ItemError{{Code: v.Code, ErrorClass: "invalid_input", Message: "Не удалось применить статус"}}
		}
		out.Outcomes = append(out.Outcomes, item)
		index++
	}
	return out, nil
}
