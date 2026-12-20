package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

func (s Store) Recipient(ctx context.Context, id string) (string, string, error) {
	var code, name string
	e := s.q(ctx).QueryRow(ctx, "SELECT code,name FROM trip_recipients WHERE id=$1", id).Scan(&code, &name)
	if errors.Is(e, pgx.ErrNoRows) {
		e = apperr.New(apperr.KindNotFound, "recipient_not_found", "Получатель не найден")
	}
	return code, name, e
}
