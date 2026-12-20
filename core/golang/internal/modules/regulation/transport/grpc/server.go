package grpc

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/api/httpbody"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	common "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/common/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/regulation/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Server struct {
	pb.UnimplementedRegulationServiceServer
	Service app.Service
}

func actor(id string) *common.Actor {
	if id == "" {
		return nil
	}
	return &common.Actor{Id: id}
}

func stamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func day(t *time.Time) *date.Date {
	if t == nil {
		return nil
	}
	year := t.Year()
	if year < 1 || year > 9999 {
		return nil
	}
	return &date.Date{Year: int32(year), Month: int32(t.Month()), Day: int32(t.Day())} // #nosec G115 -- Год проверен, месяц и день ограничены календарём.
}

func parse(d *date.Date) *time.Time {
	if d == nil {
		return nil
	}
	t := time.Date(int(d.Year), time.Month(d.Month), int(d.Day), 0, 0, 0, 0, time.UTC)
	if t.Year() != int(d.Year) || int(t.Month()) != int(d.Month) || t.Day() != int(d.Day) || d.Year < 1 || d.Year > 9999 {
		return &time.Time{}
	}
	return &t
}

func filter(p *common.PageRequest) (app.Filter, error) {
	f := app.Filter{Limit: int(p.GetPageSize())}
	if f.Limit == 0 {
		f.Limit = 50
	}
	if token := p.GetPageToken(); token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		f.After = string(b)
		if _, err := xid.Parse(f.After); e != nil || err != nil {
			return f, apperr.New(apperr.KindInvalid, "validation_failed", "Некорректный курсор")
		}
	}
	return f, nil
}

func next(id string) *common.PageResponse {
	return &common.PageResponse{NextPageToken: base64.RawURLEncoding.EncodeToString([]byte(id))}
}

func document(d domain.Document) *pb.Document {
	return &pb.Document{Id: d.ID, Title: d.Title, Recipient: &common.RecipientRef{Id: d.Recipient, Code: d.Code, Name: d.Name}, DocumentType: d.Type, ScopeDescription: d.Scope, PublishedVersions: d.Published, DraftVersions: d.Drafts, CreatedBy: actor(d.Actor), CreatedAt: stamp(&d.Created), UpdatedAt: stamp(&d.Updated)}
}

func version(v domain.Version) *pb.DocumentVersion {
	return &pb.DocumentVersion{
		Id: v.ID, DocumentId: v.Doc, Number: v.Number, Label: v.Label, Status: pb.VersionStatus(pb.VersionStatus_value["VERSION_STATUS_"+strings.ToUpper(v.Status)]), EffectiveFrom: day(&v.From), EffectiveTo: day(v.To),
		File:  &pb.StoredFile{FileName: v.File, Format: pb.DocumentFormat(pb.DocumentFormat_value["DOCUMENT_FORMAT_"+strings.ToUpper(v.Format)]), MediaType: v.Media, SizeBytes: v.Size, Sha256: v.SHA},
		Index: &pb.IndexInfo{JobId: v.Job, Attempt: v.Attempt, ChunkCount: v.Chunks, PageCount: v.Pages, IndexName: v.Index, RequestedAt: stamp(v.Requested), CompletedAt: stamp(v.Completed), ErrorCode: v.Error, ErrorMessage: v.Message},
		Notes: v.Notes, UploadedBy: actor(v.Uploader), UploadedAt: stamp(&v.Uploaded), PublishedBy: actor(v.Publisher), PublishedAt: stamp(v.Published), ClosedBy: actor(v.Closer), ClosedAt: stamp(v.Closed), CloseReason: v.Reason,
	}
}

func (s Server) CreateDocument(ctx context.Context, r *pb.CreateDocumentRequest) (*pb.CreateDocumentResponse, error) {
	v, e := s.Service.Create(ctx, domain.Document{Title: r.Title, Recipient: r.RecipientId, Type: r.DocumentType, Scope: r.ScopeDescription})
	if e != nil {
		return nil, e
	}
	return &pb.CreateDocumentResponse{Document: document(v)}, grpc.SetHeader(ctx, metadata.Pairs("x-http-code", "201"))
}

func (s Server) GetDocument(ctx context.Context, r *pb.GetDocumentRequest) (*pb.GetDocumentResponse, error) {
	v, e := s.Service.Document(ctx, r.DocumentId, false)
	if e != nil {
		return nil, e
	}
	return &pb.GetDocumentResponse{Document: document(v)}, nil
}

func (s Server) ListDocuments(ctx context.Context, r *pb.ListDocumentsRequest) (*pb.ListDocumentsResponse, error) {
	f, e := filter(r.Page)
	if e != nil {
		return nil, e
	}
	f.Recipient = r.RecipientId
	f.Query = r.TitleQuery
	f.Type = r.DocumentType
	list, e := s.Service.DB.List(ctx, f)
	if e != nil {
		return nil, e
	}
	out := &pb.ListDocumentsResponse{}
	for i, v := range list {
		if i == f.Limit {
			out.Page = next(list[i-1].ID)
			break
		}
		v.Code, v.Name, e = s.Service.Recipients.Recipient(ctx, v.Recipient)
		if e != nil {
			return nil, e
		}
		out.Documents = append(out.Documents, document(v))
	}
	return out, nil
}

func (s Server) UploadVersion(ctx context.Context, r *pb.UploadVersionRequest) (*pb.UploadVersionResponse, error) {
	from := parse(r.EffectiveFrom)
	if from == nil {
		return nil, apperr.New(apperr.KindInvalid, "effective_period_invalid", "Не задана дата начала")
	}
	v, e := s.Service.Upload(ctx, domain.Version{Doc: r.DocumentId, Label: r.Label, From: *from, To: parse(r.EffectiveTo), File: r.FileName, Format: strings.ToLower(strings.TrimPrefix(r.Format.String(), "DOCUMENT_FORMAT_")), Notes: r.Notes}, r.Content)
	if e != nil {
		return nil, e
	}
	return &pb.UploadVersionResponse{Version: version(v)}, grpc.SetHeader(ctx, metadata.Pairs("x-http-code", "201"))
}

func (s Server) ListVersions(ctx context.Context, r *pb.ListVersionsRequest) (*pb.ListVersionsResponse, error) {
	f, e := filter(r.Page)
	if e != nil {
		return nil, e
	}
	f.Doc = r.DocumentId
	p, _ := authctx.From(ctx)
	if p.Role != "analyst" {
		f.Statuses = []string{"published"}
	} else {
		for _, status := range r.Statuses {
			f.Statuses = append(f.Statuses, strings.ToLower(strings.TrimPrefix(status.String(), "VERSION_STATUS_")))
		}
	}
	list, e := s.Service.DB.Versions(ctx, f)
	if e != nil {
		return nil, e
	}
	out := &pb.ListVersionsResponse{}
	for i, v := range list {
		if i == f.Limit {
			out.Page = next(list[i-1].ID)
			break
		}
		out.Versions = append(out.Versions, version(v))
	}
	return out, nil
}

func (s Server) GetVersion(ctx context.Context, r *pb.GetVersionRequest) (*pb.GetVersionResponse, error) {
	v, e := s.Service.Version(ctx, r.DocumentId, r.VersionId)
	if e != nil {
		return nil, e
	}
	return &pb.GetVersionResponse{Version: version(v)}, nil
}

func (s Server) DownloadVersionFile(ctx context.Context, r *pb.DownloadVersionFileRequest) (*httpbody.HttpBody, error) {
	v, e := s.Service.Version(ctx, r.DocumentId, r.VersionId)
	if e != nil {
		return nil, e
	}
	if s.Service.Files == nil {
		return nil, domain.Storage
	}
	b, e := s.Service.Files.Get(ctx, v)
	if e != nil {
		return nil, domain.Storage.Wrap(e)
	}
	return &httpbody.HttpBody{ContentType: v.Media, Data: b}, grpc.SetHeader(ctx, metadata.Pairs("content-disposition", "attachment; filename*=UTF-8''"+strings.ReplaceAll(url.QueryEscape(v.File), "+", "%20")))
}

func (s Server) PublishVersion(ctx context.Context, r *pb.PublishVersionRequest) (*pb.PublishVersionResponse, error) {
	v, old, e := s.Service.Change(ctx, r.DocumentId, r.VersionId, "publish", "")
	if e != nil {
		return nil, e
	}
	out := &pb.PublishVersionResponse{Version: version(v)}
	if old != nil {
		out.ClosedPrevious = version(*old)
	}
	return out, nil
}

func (s Server) RejectVersion(ctx context.Context, r *pb.RejectVersionRequest) (*pb.RejectVersionResponse, error) {
	v, _, e := s.Service.Change(ctx, r.DocumentId, r.VersionId, "reject", r.Reason)
	if e != nil {
		return nil, e
	}
	return &pb.RejectVersionResponse{Version: version(v)}, nil
}

func (s Server) WithdrawVersion(ctx context.Context, r *pb.WithdrawVersionRequest) (*pb.WithdrawVersionResponse, error) {
	v, _, e := s.Service.Change(ctx, r.DocumentId, r.VersionId, "withdraw", r.Reason)
	if e != nil {
		return nil, e
	}
	return &pb.WithdrawVersionResponse{Version: version(v)}, nil
}

func (s Server) RetryIndexing(ctx context.Context, r *pb.RetryIndexingRequest) (*pb.RetryIndexingResponse, error) {
	v, _, e := s.Service.Change(ctx, r.DocumentId, r.VersionId, "retry", "")
	if e != nil {
		return nil, e
	}
	return &pb.RetryIndexingResponse{Version: version(v)}, nil
}

func (s Server) issue(ctx context.Context, v domain.Issue) (*pb.RegulationIssue, error) {
	code, name, e := s.Service.Recipients.Recipient(ctx, v.Recipient)
	if e != nil {
		return nil, e
	}
	return &pb.RegulationIssue{Id: v.ID, Kind: pb.IssueKind(pb.IssueKind_value["ISSUE_KIND_"+strings.ToUpper(v.Kind)]), Status: pb.IssueStatus(pb.IssueStatus_value["ISSUE_STATUS_"+strings.ToUpper(v.Status)]), Recipient: &common.RecipientRef{Id: v.Recipient, Code: code, Name: name}, VersionIds: v.Versions, DetectedInRecommendationId: v.Recommendation, Description: v.Description, DetectedAt: stamp(&v.At), ResolvedBy: actor(v.Actor), ResolvedAt: stamp(v.Resolved), Resolution: v.Resolution, DocumentByVersion: v.Docs}, nil
}

func (s Server) ListIssues(ctx context.Context, r *pb.ListIssuesRequest) (*pb.ListIssuesResponse, error) {
	f, e := filter(r.Page)
	if e != nil {
		return nil, e
	}
	f.Recipient = r.RecipientId
	for _, v := range r.Statuses {
		f.Statuses = append(f.Statuses, strings.ToLower(strings.TrimPrefix(v.String(), "ISSUE_STATUS_")))
	}
	list, e := s.Service.DB.Issues(ctx, f)
	if e != nil {
		return nil, e
	}
	out := &pb.ListIssuesResponse{}
	for i, v := range list {
		if i == f.Limit {
			out.Page = next(list[i-1].ID)
			break
		}
		item, err := s.issue(ctx, v)
		if err != nil {
			return nil, err
		}
		out.Issues = append(out.Issues, item)
	}
	return out, nil
}

func (s Server) ResolveIssue(ctx context.Context, r *pb.ResolveIssueRequest) (*pb.ResolveIssueResponse, error) {
	v, e := s.Service.DB.Resolve(ctx, r.IssueId, r.Resolution)
	if e != nil {
		return nil, e
	}
	item, e := s.issue(ctx, v)
	return &pb.ResolveIssueResponse{Issue: item}, e
}
