package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Блокировка живёт до конца транзакции. Задача использует свои короткие транзакции.
func TryJob(ctx context.Context, p *pgxpool.Pool, name string, fn func(context.Context) error) (bool, error) {
	tx, e := p.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked bool
	if e = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext($1))", "idf."+name).Scan(&locked); e != nil || !locked {
		return false, e
	}
	return true, fn(ctx)
}
