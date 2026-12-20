package gateway

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	apiv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/api/v1"
)

func writeError(w http.ResponseWriter, n int, a *apiv1.APIError) {
	b, e := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(&apiv1.ErrorResponse{Error: a, RequestId: w.Header().Get("X-Request-ID")})
	if e != nil {
		n = 500
		b = []byte(`{"error":{"code":"internal","message":"Внутренняя ошибка"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	if n == 401 {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.WriteHeader(n)
	_, _ = w.Write(b)
}

func routeError(_ context.Context, _ *runtime.ServeMux, _ runtime.Marshaler, w http.ResponseWriter, _ *http.Request, n int) {
	if n == 405 {
		writeError(w, n, &apiv1.APIError{Code: "method_not_allowed", Message: "Метод не поддерживается"})
		return
	}
	writeError(w, 404, &apiv1.APIError{Code: "route_not_found", Message: "Маршрут не найден"})
}

var defaults = map[codes.Code][2]string{
	codes.InvalidArgument:   {"validation_failed", "Проверьте поля запроса"},
	codes.Unauthenticated:   {"unauthenticated", "Требуется авторизация"},
	codes.PermissionDenied:  {"permission_denied", "Недостаточно прав"},
	codes.Unavailable:       {"dependency_unavailable", "Сервис временно недоступен"},
	codes.DeadlineExceeded:  {"deadline_exceeded", "Время ожидания истекло"},
	codes.ResourceExhausted: {"payload_too_large", "Слишком большой запрос"},
	codes.Unimplemented:     {"unimplemented", "Метод пока недоступен"},
}

func errorHandler(_ context.Context, _ *runtime.ServeMux, _ runtime.Marshaler, w http.ResponseWriter, _ *http.Request, err error) {
	s := status.Convert(err)
	n := runtime.HTTPStatusFromCode(s.Code())
	if s.Code() == codes.FailedPrecondition {
		n = 409
	}
	d := defaults[s.Code()]
	a := &apiv1.APIError{Code: d[0], Message: d[1]}
	details := &apiv1.ErrorDetails{}
	for _, v := range s.Details() {
		switch info := v.(type) {
		case *errdetails.ErrorInfo:
			if info.Domain != "idf" {
				continue
			}
			a.Code = info.Reason
			a.Message = s.Message()
			if len(info.Metadata) > 0 {
				fields := map[string]*structpb.Value{}
				for k, m := range info.Metadata {
					fields[k] = structpb.NewStringValue(m)
				}
				details.Metadata = &structpb.Struct{Fields: fields}
			}
		case *errdetails.BadRequest:
			for _, f := range info.FieldViolations {
				details.Fields = append(details.Fields, &apiv1.FieldViolation{Field: f.Field, Code: f.Reason, Message: f.Description})
			}
		}
	}
	if a.Code == "" || s.Code() == codes.Internal {
		a.Code = "internal"
		a.Message = "Внутренняя ошибка"
		n = 500
	}
	if a.Code == "payload_too_large" {
		n = 413
	}
	if details.Metadata != nil || len(details.Fields) > 0 {
		a.Details = details
	}
	writeError(w, n, a)
}
