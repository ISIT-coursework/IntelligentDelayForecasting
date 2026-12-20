package grpcserver

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
)

var kinds = map[apperr.Kind]codes.Code{
	apperr.KindInvalid: codes.InvalidArgument, apperr.KindUnauthenticated: codes.Unauthenticated, apperr.KindForbidden: codes.PermissionDenied, apperr.KindNotFound: codes.NotFound, apperr.KindConflict: codes.Aborted, apperr.KindPrecondition: codes.FailedPrecondition, apperr.KindTooLarge: codes.ResourceExhausted, apperr.KindRateLimit: codes.ResourceExhausted, apperr.KindUnavailable: codes.Unavailable, apperr.KindTimeout: codes.DeadlineExceeded, apperr.KindInternal: codes.Internal,
}
var capitals = regexp.MustCompile("([a-z0-9])([A-Z])")

func validation(err error) *apperr.Error {
	a := apperr.New(apperr.KindInvalid, "validation_failed", "Проверьте поля запроса")
	var multi interface{ AllErrors() []error }
	if errors.As(err, &multi) {
		for _, v := range multi.AllErrors() {
			var f interface {
				Field() string
				Reason() string
			}
			if errors.As(v, &f) {
				field := strings.ToLower(capitals.ReplaceAllString(f.Field(), "${1}_${2}"))
				code := "invalid_format"
				if strings.Contains(f.Reason(), "required") {
					code = "required"
				}
				a.Fields = append(a.Fields, apperr.FieldViolation{Field: field, Code: code, Message: "Недопустимое значение поля"})
			}
			if len(a.Fields) == 1000 {
				break
			}
		}
	}
	return a
}

func resolve(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return status.FromContextError(err).Err()
	}
	if status.Code(err) == codes.Unimplemented {
		return status.Error(codes.Unimplemented, "Метод пока недоступен")
	}
	var a *apperr.Error
	if !errors.As(err, &a) || kinds[a.Kind] == codes.OK || a.Kind == apperr.KindInternal {
		logger.From(ctx).ErrorContext(ctx, "Ошибка обработчика", "type", fmt.Sprintf("%T", err))
		return status.Error(codes.Internal, "Внутренняя ошибка")
	}
	info := &errdetails.ErrorInfo{Domain: "idf", Reason: a.Code, Metadata: map[string]string{}}
	for k, v := range a.Metadata {
		info.Metadata[k] = fmt.Sprint(v)
	}
	st, e := status.New(kinds[a.Kind], a.Message).WithDetails(info)
	if e != nil {
		return status.Error(codes.Internal, "Внутренняя ошибка")
	}
	if len(a.Fields) > 0 {
		bad := &errdetails.BadRequest{}
		for _, v := range a.Fields {
			bad.FieldViolations = append(bad.FieldViolations, &errdetails.BadRequest_FieldViolation{Field: v.Field, Reason: v.Code, Description: v.Message})
		}
		st, e = st.WithDetails(bad)
		if e != nil {
			return status.Error(codes.Internal, "Внутренняя ошибка")
		}
	}
	return st.Err()
}

func validate(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	if v, ok := req.(interface{ ValidateAll() error }); ok {
		if e := v.ValidateAll(); e != nil {
			return nil, resolve(ctx, validation(e))
		}
	}
	r, err := next(ctx, req)
	return r, resolve(ctx, err)
}
