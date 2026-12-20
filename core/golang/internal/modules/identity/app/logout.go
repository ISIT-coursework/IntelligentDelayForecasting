package app

import (
	"context"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

func (s Service) Logout(ctx context.Context) error {
	p, ok := authctx.From(ctx)
	if !ok || p.Kind != "user" {
		return domain.ErrToken
	}
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if e := s.DB.Revoke(ctx, p.SessionID); e != nil {
			return e
		}
		return s.DB.Audit(ctx, "identity.logout", "session", p.SessionID, p)
	})
}

func (s Service) CurrentUser(ctx context.Context) (domain.User, error) {
	p, ok := authctx.From(ctx)
	if !ok || p.Kind != "user" {
		return domain.User{}, domain.ErrToken
	}
	return s.DB.Profile(ctx, p.ID)
}
