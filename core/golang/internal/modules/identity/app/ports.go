package app

import (
	"context"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/tx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Store interface {
	Attempts(context.Context, string, time.Time) (int, error)
	Credentials(context.Context, string) (xid.ID, string, bool, error)
	Open(context.Context, Session, string) error
	Profile(context.Context, xid.ID) (domain.User, error)
	Revoke(context.Context, xid.ID) error
	Identify(context.Context, []byte, bool, time.Time, time.Duration) (authctx.Principal, error)
	Admin(context.Context, AdminCommand) (xid.ID, error)
	Audit(context.Context, string, string, xid.ID, authctx.Principal) error
}
type Passwords interface {
	Hash(string) string
	Matches(string, string) bool
}
type Service struct {
	DB                  Store
	Tx                  tx.Manager
	Clock               clock.Clock
	IDs                 xid.Generator
	Passwords           Passwords
	TTL, Idle, Window   time.Duration
	Attempts, MinLength int
}
type Session struct {
	ID, UserID       xid.ID
	Hash             []byte
	Created, Expires time.Time
}
type LoginResult struct {
	Token   string
	Expires time.Time
	User    domain.User
}
