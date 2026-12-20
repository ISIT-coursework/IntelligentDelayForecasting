package grpc

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Server struct {
	pb.UnimplementedAdvisoryServiceServer
	Service app.Service
}

func citations(list []domain.Citation) []*pb.Citation {
	var out []*pb.Citation
	for _, v := range list {
		out = append(out, &pb.Citation{CitationId: v.ID, DocumentId: v.Document, VersionId: v.Version, VersionLabel: v.Label, DocumentTitle: v.Title, SectionPath: v.Path, SectionId: v.Section, Text: v.Text})
	}
	return out
}

func status(v string) pb.AnswerStatus {
	return pb.AnswerStatus(pb.AnswerStatus_value["ANSWER_STATUS_"+strings.ToUpper(v)])
}

func recommendation(v domain.Recommendation) *pb.Recommendation {
	r := &pb.Recommendation{Id: v.ID, SituationId: v.Situation, TripId: v.Trip, VisitId: v.Visit, SnapshotId: v.Snapshot, PredictionId: v.Prediction, PlanVersion: v.Version, Question: v.Question, Status: status(v.Status), Answer: v.Text, Citations: citations(v.Citations), MissingInformation: v.Missing, Warnings: v.Warnings, DiscardedCitations: v.Discarded, RagRequestId: v.Request, GeneratorModel: v.Model, RequestedBy: &common.Actor{Id: v.Actor}, CreatedAt: timestamppb.New(v.Created)}
	for _, a := range v.Actions {
		r.Actions = append(r.Actions, &pb.ProposedAction{Kind: pb.ActionKind(pb.ActionKind_value["ACTION_KIND_"+strings.ToUpper(a.Kind)]), Description: a.Description, Condition: a.Condition, CitationIds: a.IDs})
	}
	return r
}

func (s Server) CreateRecommendation(ctx context.Context, r *pb.CreateRecommendationRequest) (*pb.CreateRecommendationResponse, error) {
	var expected *time.Time
	if r.ConfirmedExpectedArrival != nil {
		t := r.ConfirmedExpectedArrival.AsTime()
		expected = &t
	}
	v, e := s.Service.Create(ctx, r.SituationId, r.Question, expected)
	if e != nil {
		return nil, e
	}
	return &pb.CreateRecommendationResponse{Recommendation: recommendation(v)}, grpc.SetHeader(ctx, metadata.Pairs("x-http-code", "201"))
}

func (s Server) GetRecommendation(ctx context.Context, r *pb.GetRecommendationRequest) (*pb.GetRecommendationResponse, error) {
	v, e := s.Service.Get(ctx, r.RecommendationId)
	if e != nil {
		return nil, e
	}
	return &pb.GetRecommendationResponse{Recommendation: recommendation(v)}, nil
}

func (s Server) ListRecommendations(ctx context.Context, r *pb.ListRecommendationsRequest) (*pb.ListRecommendationsResponse, error) {
	if _, e := s.Service.Situations.Situation(ctx, r.SituationId); e != nil {
		return nil, e
	}
	size := int(r.Page.GetPageSize())
	if size == 0 {
		size = 50
	}
	after := ""
	if token := r.Page.GetPageToken(); token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		after = string(b)
		if _, err := xid.Parse(after); e != nil || err != nil {
			return nil, apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")
		}
	}
	list, e := s.Service.DB.List(ctx, r.SituationId, after, size)
	if e != nil {
		return nil, e
	}
	out := &pb.ListRecommendationsResponse{}
	for i, v := range list {
		if i == size {
			out.Page = &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString([]byte(list[i-1].ID))}
			break
		}
		out.Recommendations = append(out.Recommendations, recommendation(v))
	}
	return out, nil
}

func (s Server) ask(ctx context.Context, id, text string, at *date.Date, top int32, search bool) (domain.Answer, error) {
	q := domain.Query{Recipient: id, Text: text, Top: int(top)}
	if at != nil {
		q.AsOf = time.Date(int(at.Year), time.Month(at.Month), int(at.Day), 0, 0, 0, 0, time.UTC)
		if q.AsOf.Year() != int(at.Year) || int(q.AsOf.Month()) != int(at.Month) || q.AsOf.Day() != int(at.Day) || at.Year < 1 {
			return domain.Answer{}, apperr.New(apperr.KindInvalid, "validation_failed", "Недопустимая дата")
		}
	}
	return s.Service.Ask(ctx, q, search)
}

func (s Server) AskRegulations(ctx context.Context, r *pb.AskRegulationsRequest) (*pb.AskRegulationsResponse, error) {
	a, e := s.ask(ctx, r.RecipientId, r.Question, r.AsOf, 0, false)
	if e != nil {
		return nil, e
	}
	return &pb.AskRegulationsResponse{Status: status(a.Status), Answer: a.Text, Citations: citations(a.Citations), MissingInformation: a.Missing, Warnings: a.Warnings, RagRequestId: a.Request}, nil
}

func (s Server) SearchRegulations(ctx context.Context, r *pb.SearchRegulationsRequest) (*pb.SearchRegulationsResponse, error) {
	a, e := s.ask(ctx, r.RecipientId, r.Query, r.AsOf, r.TopK, true)
	if e != nil {
		return nil, e
	}
	out := &pb.SearchRegulationsResponse{RagRequestId: a.Request}
	var rank int32
	for _, v := range citations(a.Citations) {
		rank++
		out.Hits = append(out.Hits, &pb.SearchHit{Rank: rank, Citation: v})
	}
	return out, nil
}
