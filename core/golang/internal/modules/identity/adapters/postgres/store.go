package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	db "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Store struct {
	Pool *pgxpool.Pool
	IDs  xid.Generator
}

func (s Store) q(ctx context.Context) db.Querier { return db.QuerierFrom(ctx, s.Pool) }
func (s Store) Attempts(ctx context.Context, key string, window time.Time) (int, error) {
	var n int
	e := s.q(ctx).QueryRow(ctx, `INSERT INTO identity_login_throttle(key_sha256,window_start,attempts) VALUES($1,$2,1)
ON CONFLICT(key_sha256,window_start) DO UPDATE SET attempts=identity_login_throttle.attempts+1 RETURNING attempts`, key, window).Scan(&n)
	return n, e
}

func (s Store) Credentials(ctx context.Context, login string) (xid.ID, string, bool, error) {
	var id xid.ID
	var hash string
	var disabled bool
	e := s.q(ctx).QueryRow(ctx, "SELECT id,password_hash,disabled_at IS NOT NULL FROM identity_users WHERE login=$1", login).Scan(&id, &hash, &disabled)
	if errors.Is(e, pgx.ErrNoRows) {
		e = nil
	}
	return id, hash, disabled, e
}

func (s Store) Open(ctx context.Context, v app.Session, hash string) error {
	client := authctx.ClientFrom(ctx)
	// Повторная проверка под блокировкой исключает вход при одновременной смене пароля или блокировке.
	tag, e := s.q(ctx).Exec(ctx, `INSERT INTO identity_sessions(id,user_id,token_sha256,created_at,last_seen_at,expires_at,user_agent,ip)
SELECT $1,id,$3,$4,$4,$5,$6,NULLIF($7,'')::inet FROM identity_users
WHERE id=$2 AND password_hash=$8 AND disabled_at IS NULL FOR SHARE`, v.ID.String(), v.UserID.String(), v.Hash, v.Created, v.Expires, client.Agent, client.IP, hash)
	if e == nil && tag.RowsAffected() == 0 {
		return domain.ErrCredentials
	}
	return e
}

func (s Store) desks(ctx context.Context, id xid.ID) ([]domain.Desk, error) {
	rows, e := s.q(ctx).Query(ctx, `SELECT d.id,d.code,d.name FROM identity_desks d JOIN identity_user_desks ud ON d.id=ud.desk_id WHERE ud.user_id=$1 ORDER BY d.code`, id.String())
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Desk])
}

func (s Store) Profile(ctx context.Context, id xid.ID) (domain.User, error) {
	u := domain.User{ID: id}
	e := s.q(ctx).QueryRow(ctx, "SELECT login,display_name,role,time_zone FROM identity_users WHERE id=$1 AND disabled_at IS NULL", id.String()).Scan(&u.Login, &u.Name, &u.Role, &u.Zone)
	if e != nil {
		return domain.User{}, e
	}
	u.Desks, e = s.desks(ctx, id)
	return u, e
}

func (s Store) Revoke(ctx context.Context, id xid.ID) error {
	_, e := s.q(ctx).Exec(ctx, "UPDATE identity_sessions SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL", id.String())
	return e
}

func (s Store) Identify(ctx context.Context, hash []byte, key bool, now time.Time, idle time.Duration) (authctx.Principal, error) {
	q := s.q(ctx)
	var p authctx.Principal
	var e error
	if key {
		p.Kind = "integration_client"
		e = q.QueryRow(ctx, `SELECT id,role,name FROM identity_integration_clients WHERE key_sha256=$1 AND revoked_at IS NULL`, hash).Scan(&p.ID, &p.Role, &p.DisplayName)
		if e == nil {
			_, e = q.Exec(ctx, `UPDATE identity_integration_clients SET last_used_at=$2 WHERE id=$1 AND (last_used_at IS NULL OR last_used_at<=$3)`, p.ID.String(), now, now.Add(-time.Minute))
		}
	} else {
		p.Kind = "user"
		e = q.QueryRow(ctx, `SELECT u.id,u.role,u.display_name,s.id FROM identity_sessions s JOIN identity_users u ON u.id=s.user_id
WHERE s.token_sha256=$1 AND u.disabled_at IS NULL AND s.revoked_at IS NULL AND s.expires_at>$2 AND s.last_seen_at>$3`, hash, now, now.Add(-idle)).Scan(&p.ID, &p.Role, &p.DisplayName, &p.SessionID)
		if e == nil {
			_, e = q.Exec(ctx, "UPDATE identity_sessions SET last_seen_at=$2 WHERE id=$1 AND last_seen_at<=$3", p.SessionID.String(), now, now.Add(-time.Minute))
		}
		if e == nil && p.Role == "dispatcher" {
			desks, err := s.desks(ctx, p.ID)
			if err != nil {
				return p, err
			}
			for _, d := range desks {
				p.DeskIDs = append(p.DeskIDs, d.ID)
			}
		}
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return authctx.Principal{}, domain.ErrToken
	}
	return p, e
}

func (s Store) Audit(ctx context.Context, action, object string, id xid.ID, p authctx.Principal) error {
	var actor any
	if p.ID != (xid.ID{}) {
		actor = p.ID.String()
	}
	_, e := s.q(ctx).Exec(ctx, `INSERT INTO audit_entries(id,action,object_type,object_id,actor_id,actor_kind,actor_role,at,summary,correlation_id)
VALUES($1,$2,$3,$4,$5,$6,$7,now(),$2,$8)`, s.IDs.New().String(), action, object, id.String(), actor, p.Kind, p.Role, authctx.ClientFrom(ctx).RequestID)
	return e
}

func (s Store) Cleanup(ctx context.Context) error {
	_, e := s.q(ctx).Exec(ctx, `DELETE FROM identity_sessions WHERE expires_at<now()-interval '7 days';
DELETE FROM identity_login_throttle WHERE window_start<now()-interval '1 day'`)
	return e
}
