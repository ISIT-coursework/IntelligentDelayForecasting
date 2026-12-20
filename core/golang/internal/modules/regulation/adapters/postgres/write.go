package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func (s Store) audit(ctx context.Context, id, kind, action string) error {
	p, ok := authctx.From(ctx)
	var actor any
	if ok {
		actor = p.ID.String()
	} else {
		p.Kind = "system"
	}
	_, e := s.q(ctx).Exec(ctx, "INSERT INTO audit_entries(id,object_id,object_type,action,actor_id,actor_kind,actor_role,at,summary) VALUES($1,$2,$3,$4,$5,$6,$7,now(),$4)", s.Writer.IDs.New().String(), id, kind, "regulation."+action, actor, p.Kind, p.Role)
	return e
}

func (s Store) Create(ctx context.Context, d domain.Document) error {
	_, e := s.q(ctx).Exec(ctx, "INSERT INTO regulation_documents(id,title,recipient_id,document_type,scope_description,created_by,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7)", d.ID, d.Title, d.Recipient, d.Type, d.Scope, d.Actor, d.Created)
	if e != nil {
		return e
	}
	return s.audit(ctx, d.ID, "regulation_document", "created")
}

func (s Store) Insert(ctx context.Context, v *domain.Version) error {
	q := s.q(ctx)
	var existing string
	e := q.QueryRow(ctx, "SELECT id FROM regulation_versions WHERE document_id=$1 AND label=$2", v.Doc, v.Label).Scan(&existing)
	if e == nil {
		return apperr.New(apperr.KindConflict, "version_label_taken", "Обозначение версии уже занято").With(map[string]any{"version_id": existing})
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	return q.QueryRow(ctx, `INSERT INTO regulation_versions(id,document_id,number,label,status,effective_from,effective_to,file_name,format,media_type,size_bytes,sha256,object_key,notes,uploaded_by,uploaded_at,version)
VALUES($1,$2,(SELECT coalesce(max(number),0)+1 FROM regulation_versions WHERE document_id=$2),$3,'uploaded',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,1) RETURNING number`, v.ID, v.Doc, v.Label, v.From, v.To, v.File, v.Format, v.Media, v.Size, v.SHA, v.Key, v.Notes, v.Uploader, v.Uploaded).Scan(&v.Number)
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

func (s Store) Save(ctx context.Context, d domain.Document, v domain.Version, prev *domain.Version, action string) error {
	q := s.q(ctx)
	_, e := q.Exec(ctx, `UPDATE regulation_versions SET status=$2,index_job_id=$3,index_attempt=$4,chunk_count=$5,page_count=$6,index_name=$7,index_requested_at=$8,index_completed_at=$9,index_error_code=$10,index_error_message=$11,published_by=nullif($12,'')::uuid,published_at=$13,closed_by=nullif($14,'')::uuid,closed_at=$15,close_reason=$16,version=version+1 WHERE id=$1`, v.ID, v.Status, v.Job, v.Attempt, v.Chunks, v.Pages, v.Index, v.Requested, v.Completed, v.Error, v.Message, v.Publisher, v.Published, v.Closer, v.Closed, v.Reason)
	if e != nil {
		return e
	}
	if e = s.audit(ctx, v.ID, "regulation_version", action); e != nil {
		return e
	}
	topic, key := "idf.regulation.events.v1", v.Doc
	var payload proto.Message
	switch action {
	case "index_requested":
		_, e = q.Exec(ctx, "INSERT INTO regulation_index_jobs(id,version_id,attempt,requested_at) VALUES($1,$2,$3,$4)", v.Job, v.ID, v.Attempt, v.Requested)
		if e != nil {
			return e
		}
		topic = "idf.regulation.index-requests.v1"
		key = v.ID
		payload = &events.RegulationIndexRequested{JobId: v.Job, Attempt: v.Attempt, DocumentId: v.Doc, VersionId: v.ID, VersionLabel: v.Label, DocumentTitle: d.Title, DocumentType: d.Type, RecipientCode: d.Code, EffectiveFrom: day(&v.From), EffectiveTo: day(v.To), ObjectBucket: s.Bucket, ObjectKey: v.Key, Format: v.Format, MediaType: v.Media, Sha256: v.SHA, SizeBytes: v.Size, RequestedAt: timestamppb.New(*v.Requested)}
	case "index_completed":
		_, e = q.Exec(ctx, "UPDATE regulation_index_jobs SET completed_at=$2,outcome=$3,error_code=$4 WHERE id=$1", v.Job, v.Completed, v.Status, v.Error)
		return e
	case "publish":
		msg := &events.RegulationVersionPublished{DocumentId: v.Doc, VersionId: v.ID, RecipientCode: d.Code, EffectiveFrom: day(&v.From), EffectiveTo: day(v.To), PublishedAt: timestamppb.New(*v.Published)}
		if prev != nil {
			_, e = q.Exec(ctx, "UPDATE regulation_versions SET effective_to=$2,version=version+1 WHERE id=$1", prev.ID, prev.To)
			if e != nil {
				return e
			}
			msg.ClosedVersionId = prev.ID
			msg.ClosedVersionEffectiveTo = day(prev.To)
		}
		payload = msg
	case "withdraw":
		payload = &events.RegulationVersionWithdrawn{DocumentId: v.Doc, VersionId: v.ID, RecipientCode: d.Code, WithdrawnAt: timestamppb.New(*v.Closed)}
	default:
		return nil
	}
	id, e := xid.Parse(v.ID)
	if e != nil {
		return e
	}
	return s.Writer.Add(ctx, topic, key, payload, outbox.Meta{AggregateID: id, AggregateType: "regulation_version", CorrelationID: v.ID})
}
