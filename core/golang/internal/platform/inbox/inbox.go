package inbox

import (
	"context"
	"errors"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func Claim(ctx context.Context, consumer string, id xid.ID) (bool, error) {
	t, ok := postgres.Transaction(ctx)
	if !ok {
		return false, errors.New("inbox требует транзакцию")
	}
	tag, e := t.Exec(ctx, "INSERT INTO inbox_messages(consumer,event_id,processed_at) VALUES($1,$2,now()) ON CONFLICT DO NOTHING", consumer, id.String())
	return tag.RowsAffected() == 1, e
}
