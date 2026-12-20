package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Files interface {
	Put(context.Context, domain.Version, []byte) error
	Get(context.Context, domain.Version) ([]byte, error)
	Orphans(context.Context, time.Time, func(context.Context, string) (bool, error)) error
}
type Recipients interface {
	Recipient(context.Context, string) (string, string, error)
}
type Filter struct {
	Recipient, Type, Query, Doc, After string
	Statuses                           []string
	Limit                              int
}
type Store interface {
	Create(context.Context, domain.Document) error
	Document(context.Context, string, bool) (domain.Document, error)
	List(context.Context, Filter) ([]domain.Document, error)
	Version(context.Context, string, string, bool) (domain.Version, error)
	Versions(context.Context, Filter) ([]domain.Version, error)
	Insert(context.Context, *domain.Version) error
	Save(context.Context, domain.Document, domain.Version, *domain.Version, string) error
	Overlap(context.Context, domain.Version) ([]domain.Version, error)
	Issues(context.Context, Filter) ([]domain.Issue, error)
	Resolve(context.Context, string, string) (domain.Issue, error)
	Report(context.Context, domain.Issue) error
	Allowed(context.Context, string, time.Time) (map[string]string, error)
	Expired(context.Context, time.Time) ([]domain.Result, error)
	Referenced(context.Context, string) (bool, error)
}
type Service struct {
	DB         Store
	Files      Files
	Recipients Recipients
	Tx         tx.Manager
	IDs        xid.Generator
	Clock      clock.Clock
	Formats    []string
	Max        int
	Size       int64
	Timeout    time.Duration
}

func (s Service) Document(ctx context.Context, id string, lock bool) (domain.Document, error) {
	d, e := s.DB.Document(ctx, id, lock)
	if e != nil {
		return d, e
	}
	d.Code, d.Name, e = s.Recipients.Recipient(ctx, d.Recipient)
	return d, e
}

func (s Service) Create(ctx context.Context, d domain.Document) (domain.Document, error) {
	p, _ := authctx.From(ctx)
	d.ID = s.IDs.New().String()
	d.Actor = p.ID.String()
	d.Created = s.Clock.Now()
	d.Updated = d.Created
	var e error
	d.Code, d.Name, e = s.Recipients.Recipient(ctx, d.Recipient)
	if e != nil {
		return d, e
	}
	return d, s.Tx.WithinTx(ctx, func(ctx context.Context) error { return s.DB.Create(ctx, d) })
}

func (s Service) Upload(ctx context.Context, v domain.Version, b []byte) (domain.Version, error) {
	if _, e := s.Document(ctx, v.Doc, false); e != nil {
		return v, e
	}
	if !slices.Contains(s.Formats, v.Format) {
		return v, apperr.New(apperr.KindInvalid, "unsupported_format", "Формат не поддерживается")
	}
	if int64(len(b)) > s.Size {
		return v, apperr.New(apperr.KindTooLarge, "payload_too_large", "Файл слишком большой")
	}
	if !domain.Signature(v.Format, b) {
		return v, apperr.New(apperr.KindInvalid, "file_signature_mismatch", "Содержимое файла не соответствует формату")
	}
	if v.From.IsZero() || v.To != nil && v.To.Before(v.From) {
		return v, apperr.New(apperr.KindInvalid, "effective_period_invalid", "Проверьте срок действия")
	}
	p, _ := authctx.From(ctx)
	v.ID = s.IDs.New().String()
	v.Uploader = p.ID.String()
	v.Uploaded = s.Clock.Now()
	v.Status = "uploaded"
	v.Media = map[string]string{"pdf": "application/pdf", "markdown": "text/markdown", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "xml": "application/xml"}[v.Format]
	ext := v.Format
	if ext == "markdown" {
		ext = "md"
	}
	hash := sha256.Sum256(b)
	v.SHA = hex.EncodeToString(hash[:])
	v.Size = int64(len(b))
	v.Key = "regulations/" + v.Doc + "/" + v.ID + "/" + v.SHA + "." + ext
	if s.Files == nil {
		return v, domain.Storage
	}
	if e := s.Files.Put(ctx, v, b); e != nil {
		return v, domain.Storage.Wrap(e)
	}
	initial := v
	e := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		v = initial
		d, err := s.Document(ctx, v.Doc, true)
		if err != nil {
			return err
		}
		if err = s.DB.Insert(ctx, &v); err != nil {
			return err
		}
		return s.index(ctx, d, &v)
	})
	return v, e
}

func (s Service) index(ctx context.Context, d domain.Document, v *domain.Version) error {
	if int(v.Attempt) >= s.Max {
		return apperr.New(apperr.KindPrecondition, "index_attempts_exhausted", "Исчерпаны попытки индексации")
	}
	now := s.Clock.Now()
	v.Status = "indexing"
	v.Requested = &now
	v.Completed = nil
	v.Attempt++
	v.Job = s.IDs.New().String()
	v.Error = ""
	v.Message = ""
	return s.DB.Save(ctx, d, *v, nil, "index_requested")
}

func (s Service) Change(ctx context.Context, doc, id, action, reason string) (v domain.Version, prev *domain.Version, err error) {
	p, _ := authctx.From(ctx)
	now := s.Clock.Now()
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		prev = nil
		d, e := s.Document(ctx, doc, true)
		if e != nil {
			return e
		}
		v, e = s.DB.Version(ctx, doc, id, true)
		if e != nil {
			return e
		}
		if !domain.Allowed(v.Status, action) {
			return apperr.New(apperr.KindPrecondition, "version_invalid_state", "Недопустимый статус версии").With(map[string]any{"current_status": v.Status})
		}
		switch action {
		case "retry":
			return s.index(ctx, d, &v)
		case "publish":
			list, e := s.DB.Overlap(ctx, v)
			if e != nil {
				return e
			}
			if len(list) > 0 {
				old := list[0]
				if len(list) != 1 || old.To != nil || !old.From.Before(v.From) {
					return apperr.New(apperr.KindConflict, "effective_period_overlap", "Периоды действия пересекаются").With(map[string]any{"conflicting_version_id": old.ID})
				}
				end := v.From.AddDate(0, 0, -1)
				old.To = &end
				prev = &old
			}
			v.Status = "published"
			v.Publisher = p.ID.String()
			v.Published = &now
		case "reject", "withdraw":
			v.Status = "rejected"
			if action == "withdraw" {
				v.Status = "withdrawn"
			}
			v.Closer = p.ID.String()
			v.Closed = &now
			v.Reason = reason
		}
		return s.DB.Save(ctx, d, v, prev, action)
	})
	return v, prev, err
}

func (s Service) Complete(ctx context.Context, r domain.Result) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		v, e := s.DB.Version(ctx, "", r.ID, true)
		if e != nil {
			return e
		}
		if v.Status != "indexing" || v.Job != r.Job || v.Attempt != r.Attempt {
			return nil
		}
		d, e := s.Document(ctx, v.Doc, false)
		if e != nil {
			return e
		}
		v.Completed = &r.At
		v.Status = "index_failed"
		v.Error = r.Code
		v.Message = r.Message
		if r.Outcome == "succeeded" {
			if r.SHA != v.SHA {
				v.Error = "checksum_mismatch"
			} else {
				v.Status = "indexed"
				v.Chunks = r.Chunks
				v.Pages = r.Pages
				v.Index = r.Index
			}
		}
		if e = s.DB.Save(ctx, d, v, nil, "index_completed"); e != nil {
			return e
		}
		if r.Outcome == "failed_transient" && int(v.Attempt) < s.Max {
			return s.index(ctx, d, &v)
		}
		return nil
	})
}

func (s Service) Version(ctx context.Context, doc, id string) (domain.Version, error) {
	v, e := s.DB.Version(ctx, doc, id, false)
	if e != nil {
		return v, e
	}
	p, _ := authctx.From(ctx)
	if p.Role != "analyst" && v.Status != "published" {
		return domain.Version{}, domain.Missing
	}
	return v, nil
}

func (s Service) Watch(ctx context.Context) error {
	list, e := s.DB.Expired(ctx, s.Clock.Now().Add(-s.Timeout))
	if e != nil {
		return e
	}
	for _, r := range list {
		if e = s.Complete(ctx, r); e != nil {
			return e
		}
	}
	return nil
}
