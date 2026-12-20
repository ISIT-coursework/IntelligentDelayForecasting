package grpcserver

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	access "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/access/v1"
	obs "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/observability/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

type Authenticator interface {
	Authenticate(context.Context, string) (authctx.Principal, error)
}
type Policy struct {
	Access *access.AccessRule
	Trace  *obs.TraceRule
}
type Registry map[string]Policy

func Policies() (Registry, error) {
	rules := Registry{}
	var err error
	protoregistry.GlobalFiles.RangeFiles(func(f protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(f.Package()), "idf.") {
			return true
		}
		for i := 0; i < f.Services().Len(); i++ {
			s := f.Services().Get(i)
			for j := 0; j < s.Methods().Len(); j++ {
				m := s.Methods().Get(j)
				name := "/" + string(s.FullName()) + "/" + string(m.Name())
				a, _ := proto.GetExtension(m.Options(), access.E_Access).(*access.AccessRule)
				if a.GetAuthentication() != access.Authentication_AUTHENTICATION_PUBLIC && (a.GetAuthentication() != access.Authentication_AUTHENTICATION_REQUIRED || len(a.GetRoles()) == 0) {
					err = fmt.Errorf("нет политики доступа %s", name)
					return false
				}
				tr, _ := proto.GetExtension(m.Options(), obs.E_Trace).(*obs.TraceRule)
				rules[name] = Policy{a, tr}
			}
		}
		return true
	})
	return rules, err
}

func (s *Server) authorize(ctx context.Context, req any, i *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	rule, ok := s.rules[i.FullMethod]
	if !ok {
		return nil, forbidden()
	}
	if rule.Access.GetAuthentication() == access.Authentication_AUTHENTICATION_PUBLIC {
		return next(ctx, req)
	}
	values := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(values) != 1 {
		return nil, unauthorized()
	}
	scheme, bearer, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || bearer == "" {
		return nil, unauthorized()
	}
	p, e := s.auth.Authenticate(ctx, bearer)
	if e != nil {
		return nil, unauthorized()
	}
	role := access.Role(access.Role_value["ROLE_"+strings.ToUpper(p.Role)])
	if role == 0 || !slices.Contains(rule.Access.Roles, role) {
		return nil, forbidden()
	}
	return next(authctx.With(ctx, p), req)
}

func forbidden() error {
	return status.Error(codes.PermissionDenied, "Недостаточно прав")
}

func unauthorized() error {
	return status.Error(codes.Unauthenticated, "Требуется авторизация")
}
