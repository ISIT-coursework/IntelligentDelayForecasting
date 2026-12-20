package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

func (s Store) Report(ctx context.Context, v domain.Issue) error {
	if v.Versions == nil {
		v.Versions = []string{}
	}
	slices.Sort(v.Versions)
	v.Versions = slices.Compact(v.Versions)
	key := v.Kind + ":" + v.Recipient + ":" + strings.Join(v.Versions, ",")
	_, e := s.q(ctx).Exec(ctx, `INSERT INTO regulation_issues(id,kind,status,recipient_id,version_ids,dedup_key,detected_in_recommendation_id,description,detected_at) VALUES($1,$2,'open',$3,$4::text[]::uuid[],$5,$6,$7,now()) ON CONFLICT(dedup_key) WHERE status='open' DO NOTHING`, s.Writer.IDs.New().String(), v.Kind, v.Recipient, v.Versions, key, v.Recommendation, v.Description)
	return e
}

const issues = `SELECT id,kind,status,recipient_id,coalesce(detected_in_recommendation_id::text,''),description,coalesce(resolved_by::text,''),coalesce(resolution,''),detected_at,resolved_at,version_ids::text[],(SELECT jsonb_object_agg(v.id,v.document_id) FROM regulation_versions v WHERE v.id=ANY(i.version_ids)) FROM regulation_issues i `

func issue(r pgx.Row) (domain.Issue, error) {
	var i domain.Issue
	e := r.Scan(&i.ID, &i.Kind, &i.Status, &i.Recipient, &i.Recommendation, &i.Description, &i.Actor, &i.Resolution, &i.At, &i.Resolved, &i.Versions, &i.Docs)
	if errors.Is(e, pgx.ErrNoRows) {
		e = apperr.New(apperr.KindNotFound, "regulation_issue_not_found", "Проблема не найдена")
	}
	return i, e
}

func (s Store) Issues(ctx context.Context, f app.Filter) ([]domain.Issue, error) {
	rows, e := s.q(ctx).Query(ctx, issues+" WHERE ($1='' OR recipient_id::text=$1) AND ($2::text[] IS NULL OR status=ANY($2)) AND id::text>$3 ORDER BY id LIMIT $4", f.Recipient, f.Statuses, f.After, f.Limit+1)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Issue, error) { return issue(row) })
}

func (s Store) Resolve(ctx context.Context, id, text string) (domain.Issue, error) {
	p, _ := authctx.From(ctx)
	q := s.q(ctx)
	tag, e := q.Exec(ctx, "UPDATE regulation_issues SET status='resolved',resolved_by=$2,resolved_at=now(),resolution=$3 WHERE id=$1 AND status='open'", id, p.ID.String(), text)
	if e != nil {
		return domain.Issue{}, e
	}
	v, e := issue(q.QueryRow(ctx, issues+" WHERE id=$1", id))
	if e == nil && tag.RowsAffected() == 0 {
		return v, apperr.New(apperr.KindPrecondition, "issue_already_resolved", "Проблема уже закрыта")
	}
	return v, e
}
