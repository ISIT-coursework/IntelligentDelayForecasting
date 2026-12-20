package grpcserver

import (
	"context"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	access "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/access/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/analytics/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/decision/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/forecast/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/identity/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/integration/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/monitoring/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/regulation/v1"
	_ "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

type roleToken struct{}

func (roleToken) Authenticate(_ context.Context, bearer string) (authctx.Principal, error) {
	return authctx.Principal{Role: bearer}, nil
}

func TestAccessMatrix(t *testing.T) {
	rules, e := Policies()
	if e != nil {
		t.Fatal(e)
	}
	if len(rules) == 0 {
		t.Fatal("нет методов")
	}
	s := Server{rules: rules, auth: roleToken{}}
	for method, policy := range rules {
		for _, token := range []string{"", "analyst", "dispatcher", "tms_integration", "telematics_integration", "unknown"} {
			ctx := t.Context()
			if token != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer "+token))
			}
			want := codes.OK
			public := policy.Access.Authentication == access.Authentication_AUTHENTICATION_PUBLIC
			if !public {
				role := access.Role(access.Role_value["ROLE_"+strings.ToUpper(token)])
				switch {
				case token == "":
					want = codes.Unauthenticated
				case !slices.Contains(policy.Access.Roles, role):
					want = codes.PermissionDenied
				}
			}
			called := false
			_, err := s.authorize(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, func(ctx context.Context, _ any) (any, error) {
				called = true
				if p, ok := authctx.From(ctx); !public && (!ok || p.Role != token) {
					t.Error(method, token)
				}
				return nil, nil
			})
			if status.Code(err) != want || called != (want == codes.OK) {
				t.Errorf("%s %q: %v, ожидалось %v", method, token, err, want)
			}
		}
	}
}
