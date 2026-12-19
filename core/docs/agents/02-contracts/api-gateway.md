# API-гейтвей и gRPC-сервер

Гейтвей **генерируется из контрактов** (`*.pb.gw.go`) и работает в том же процессе, что и бизнес-логика,
но вызывает её через gRPC-клиент к собственному серверу (D-05). Так HTTP и gRPC проходят через
одну и ту же цепочку интерсепторов.

```
HTTP-клиент ──► chi router ──► служебные маршруты (/healthz, /readyz, /swagger, /openapi)
                    │
                    └─► runtime.ServeMux (grpc-gateway)
                            │  RegisterXxxHandlerClient(ctx, mux, NewXxxClient(conn))
                            ▼
                     grpc.ClientConn (bufconn, in-process)
                            │
                            ▼
                     grpc.Server ── интерсепторы ──► transport/grpc модулей ──► app
                            ▲
gRPC-клиент (внутр.) ───────┘ (grpc.addr = 127.0.0.1:9090)
```

## Пакет `internal/platform/grpcserver`

### Цепочка unary-интерсепторов (порядок обязателен)

| # | Интерсептор | Поведение |
| --- | --- | --- |
| 1 | `recovery` | panic → `codes.Internal`, лог `Error` со стеком |
| 2 | `requestid` | Берёт `x-request-id` из metadata или генерирует UUIDv7; кладёт в ctx и в trailer |
| 3 | `logging` | Лог-строка на завершение: rpc, код, длительность, principal_id, request_id. Тела не логируются |
| 4 | `metrics` | `idf_grpc_requests_total{method,code}`, `idf_grpc_request_duration_seconds{method}` |
| 5 | `deadline` | Если у входящего ctx нет дедлайна — ставит `http.request_timeouts[method]` или `default` |
| 6 | `authentication` | См. ниже |
| 7 | `access` | Проверка роли по `AccessRule` метода |
| 8 | `validation` | `req.(interface{ ValidateAll() error })` → при ошибке `InvalidArgument` + `errdetails.BadRequest` |
| 9 | `errors` | Ошибка обработчика `*apperr.Error` → `status` с `errdetails.ErrorInfo{Reason: code, Domain: "idf"}` + `BadRequest` для полей; прочие ошибки → `Internal` (причина в лог) |
| 10 | `traceattrs` | Ставит на серверный спан `idf.principal.role`, `idf.request_id`, `idf.critical` (из реестра `(idf.observability.v1.trace)`); после обработки — `idf.slow` по порогу и `idf.error.code`. Стоит последним, чтобы видеть итоговый код |

Серверный спан создаёт `grpc.StatsHandler(otelgrpc.NewServerHandler())` (не интерсептор) — он охватывает всю
цепочку. Статус спана — по таблице [tracing.md](../04-infrastructure/tracing.md) §7.

Реестр правил трассировки строится при старте так же, как реестр доступа (`proto.GetExtension(md.Options(),
observabilityv1.E_Trace)`); отсутствие опции допустимо (значения по умолчанию из `tracing`).

### Аутентификация

1. Метод с `AUTHENTICATION_PUBLIC` — пропуск; Principal может отсутствовать.
2. Иначе читается metadata `authorization` = `Bearer <token>`. Отсутствует/некорректен → `Unauthenticated`
   (`unauthenticated`).
3. `identity.Authenticator.Authenticate(ctx, token) (authctx.Principal, error)`:
   - токен начинается с `idfk_` → API-ключ интеграции (`identity_integration_clients`);
   - иначе → токен сеанса (`identity_sessions`), проверка `expires_at`, `idle` и `user.disabled`;
   - успешная проверка сеанса продлевает `last_seen_at` не чаще раза в минуту.
4. Principal кладётся в ctx (`authctx.With(ctx, p)`).

```go
// platform/authctx
type Principal struct {
    ID          xid.ID
    Kind        PrincipalKind // User | IntegrationClient
    Role        Role          // Dispatcher | Analyst | TmsIntegration | TelematicsIntegration
    DisplayName string
    DeskIDs     []xid.ID      // только для Dispatcher
    SessionID   xid.ID        // только для User
}
func (p Principal) CanReadAllDesks() bool       // Analyst
func (p Principal) CanAccessDesk(id xid.ID) bool // Analyst: true; Dispatcher: id ∈ DeskIDs; иначе false
```

### Политика доступа

При старте `grpcserver.BuildAccessRegistry(server.GetServiceInfo())`:

```go
for each service, method registered:
    md := protoregistry.GlobalFiles.FindDescriptorByName(fullMethod)
    rule := proto.GetExtension(md.Options(), accessv1.E_Access).(*accessv1.AccessRule)
    if rule == nil || rule.Authentication == UNSPECIFIED  -> return error (процесс не стартует)
    if rule.Authentication == REQUIRED && len(rule.Roles) == 0 -> error
    registry["/"+service+"/"+method] = rule
```

Интерсептор `access`: роль принципала ∉ `rule.Roles` → `PermissionDenied` с кодом `permission_denied`.
Метод отсутствует в реестре → `PermissionDenied` (защита по умолчанию).

## Пакет `internal/platform/gateway`

### `runtime.ServeMux` — опции (обязательные)

```go
runtime.NewServeMux(
    runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.HTTPBodyMarshaler{
        Marshaler: &runtime.JSONPb{
            MarshalOptions:   protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: false},
            UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: false},
        },
    }),
    runtime.WithIncomingHeaderMatcher(incoming),  // authorization, x-request-id, idempotency-key -> metadata
    runtime.WithOutgoingHeaderMatcher(outgoing),  // x-request-id -> X-Request-ID; остальное не отдаём
    runtime.WithErrorHandler(errorHandler),       // ErrorResponse, см. error-catalog.md
    runtime.WithRoutingErrorHandler(routingErrorHandler), // 404 route_not_found, 405 method_not_allowed
    runtime.WithForwardResponseOption(setStatusFromMetadata), // 201 для Create*, см. ниже
    runtime.WithMetadata(traceMetadata),          // traceparent текущего HTTP-спана -> gRPC metadata;
                                                  // переименовывает HTTP-спан в "{METHOD} {runtime.HTTPPathPattern}"
)
```

- `DiscardUnknown: false` — неизвестное поле в JSON = 400 (IF-06: строгая проверка структуры).
- Ответы `Create*` и `UploadVersion` возвращают HTTP 201: обработчик ставит header metadata
  `x-http-code: 201`, forward-опция переносит его в статус и удаляет заголовок.
- `RecordDecision`: 201 для нового решения, 200 при `replayed=true`.

### chi-роутер

Middleware (по порядку): `otelhttp` (публичная точка: внешний `traceparent` → link, кроме `tracing.trusted_parent_cidrs`;
служебные маршруты не трассируются), `RealIP` (только из `trusted_proxies`), `RequestID` (заголовок `X-Request-ID`),
`Recoverer`, `CORS`, `BodyLimit(http.body_limit_bytes)` → 413 `payload_too_large`, security headers
(`X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`).

### Регистрация

`gateway.Register(ctx, mux, conn)` вызывает `RegisterXxxHandlerClient` для КАЖДОГО сервиса из
`gen/go/idf/*`. Тест `gateway_test.go` сверяет список зарегистрированных сервисов со списком в
`protoregistry` (сервисы пакета `idf.*.v1`, кроме `idf.events`) — забытый сервис ломает тест.

## Дедлайны и большие тела

- Гейтвей передаёт `Grpc-Timeout` из HTTP-заголовка, если клиент его прислал; иначе действует интерсептор `deadline`.
- `grpc.max_recv_bytes` и `http.body_limit_bytes` согласованы с лимитом файла 10 МиБ (base64 ≈ 13,4 МиБ).

## Тесты гейтвея (обязательные)

- Политика: каждый RPC из реестра имеет правило (`access_test.go`).
- Неизвестное поле JSON → 400 `validation_failed`.
- Нет токена на REQUIRED → 401; чужая роль → 403; публичный `Login` без токена → проходит.
- Ошибка домена с метаданными → тело `ErrorResponse` с `details.metadata`.
- `DownloadVersionFile` возвращает `Content-Type` оригинала и `Content-Disposition: attachment`.
