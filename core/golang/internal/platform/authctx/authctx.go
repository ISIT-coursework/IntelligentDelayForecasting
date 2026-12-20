package authctx

import (
	"context"
	"slices"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Principal struct {
	ID, SessionID           xid.ID
	Kind, Role, DisplayName string
	DeskIDs                 []xid.ID
}
type key struct{}

func With(ctx context.Context, p Principal) context.Context { return context.WithValue(ctx, key{}, p) }

func From(ctx context.Context) (Principal, bool) { p, ok := ctx.Value(key{}).(Principal); return p, ok }

type (
	Client    struct{ IP, Agent, RequestID string }
	clientKey struct{}
)

func WithClient(ctx context.Context, c Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}
func ClientFrom(ctx context.Context) Client { c, _ := ctx.Value(clientKey{}).(Client); return c }
func (p Principal) CanReadAllDesks() bool   { return p.Role == "analyst" }
func (p Principal) CanAccessDesk(id xid.ID) bool {
	return p.CanReadAllDesks() || p.Role == "dispatcher" && slices.Contains(p.DeskIDs, id)
}
