package grpc

import (
	"context"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	access "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/access/v1"
	pb "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/identity/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
)

type Auth struct {
	pb.UnimplementedAuthServiceServer
	Service app.Service
}

func profile(u domain.User) *pb.User {
	v := &pb.User{Id: u.ID.String(), Login: u.Login, DisplayName: u.Name, TimeZone: u.Zone, Role: access.Role(access.Role_value["ROLE_"+strings.ToUpper(u.Role)])}
	for _, d := range u.Desks {
		v.Desks = append(v.Desks, &pb.Desk{Id: d.ID.String(), Code: d.Code, Name: d.Name})
	}
	return v
}

func (a Auth) Login(ctx context.Context, r *pb.LoginRequest) (*pb.LoginResponse, error) {
	v, e := a.Service.Login(ctx, r.Login, r.Password)
	if e != nil {
		return nil, e
	}
	return &pb.LoginResponse{AccessToken: v.Token, ExpiresAt: timestamppb.New(v.Expires), User: profile(v.User)}, nil
}

func (a Auth) Logout(ctx context.Context, _ *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	if e := a.Service.Logout(ctx); e != nil {
		return nil, e
	}
	return &pb.LogoutResponse{}, nil
}

func (a Auth) GetCurrentUser(ctx context.Context, _ *pb.GetCurrentUserRequest) (*pb.GetCurrentUserResponse, error) {
	u, e := a.Service.CurrentUser(ctx)
	if e != nil {
		return nil, e
	}
	return &pb.GetCurrentUserResponse{User: profile(u)}, nil
}
