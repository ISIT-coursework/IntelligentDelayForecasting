package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func (s Store) Admin(ctx context.Context, c app.AdminCommand) (xid.ID, error) {
	q := s.q(ctx)
	id := c.ID
	var e error
	switch c.Action {
	case "create-desk":
		_, e = q.Exec(ctx, "INSERT INTO identity_desks(id,code,name,created_at) VALUES($1,$2,$3,now())", id.String(), c.Code, c.Name)
	case "create-user":
		_, e = q.Exec(ctx, `INSERT INTO identity_users(id,login,display_name,role,password_hash,time_zone,created_at,updated_at)
VALUES($1,$2,$3,$4,$5,$6,now(),now())`, id.String(), c.Login, c.Name, c.Role, c.PasswordHash, c.Zone)
		if e != nil {
			return id, e
		}
		for _, desk := range c.Desks {
			tag, err := q.Exec(ctx, "INSERT INTO identity_user_desks(user_id,desk_id) SELECT $1,id FROM identity_desks WHERE code=$2", id.String(), desk)
			if err != nil {
				return id, err
			}
			if tag.RowsAffected() != 1 {
				return id, errors.New("неизвестный участок")
			}
		}
	case "set-password":
		e = q.QueryRow(ctx, "UPDATE identity_users SET password_hash=$2,updated_at=now() WHERE login=$1 RETURNING id", c.Login, c.PasswordHash).Scan(&id)
	case "disable-user":
		e = q.QueryRow(ctx, "UPDATE identity_users SET disabled_at=now(),updated_at=now() WHERE login=$1 RETURNING id", c.Login).Scan(&id)
		if e == nil {
			_, e = q.Exec(ctx, "UPDATE identity_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL", id.String())
		}
	case "create-api-key":
		_, e = q.Exec(ctx, "INSERT INTO identity_integration_clients(id,name,role,key_prefix,key_sha256,created_at) VALUES($1,$2,$3,$4,$5,now())", id.String(), c.Name, c.Role, c.Prefix, c.KeyHash)
	case "revoke-api-key":
		e = q.QueryRow(ctx, "UPDATE identity_integration_clients SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL RETURNING id", id.String()).Scan(&id)
	default:
		return id, errors.New("неизвестная команда")
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return id, errors.New("запись не найдена")
	}
	return id, e
}
