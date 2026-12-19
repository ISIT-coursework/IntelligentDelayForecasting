# Правила proto-контрактов

## Пакеты и файлы

- Пакет: `idf.<context>.v1`; каталог `proto/idf/<context>/v1/`. Контексты совпадают с модулями.
- Файлы: `<context>.proto` — ресурсы и enum; `<context>_service.proto` — сервис и Request/Response.
- `go_package` в файлах НЕ пишется — его задаёт managed mode (`buf.gen.yaml`):
  `…/core/golang/gen/go/idf/<context>/v1;<context>v1`.
- События — только в `idf.events.v1`. Внешние контракты событий (прогноз, индексация) НЕ импортируют
  API-пакеты — их читают Python-сервисы.

## RPC

Каждый RPC ОБЯЗАН иметь три опции:

```proto
rpc RecordDecision(RecordDecisionRequest) returns (RecordDecisionResponse) {
  option (idf.access.v1.access) = {
    authentication: AUTHENTICATION_REQUIRED
    roles: [ROLE_DISPATCHER]
  };
  option (google.api.http) = {post: "/v1/situations/{situation_id}/decisions" body: "*"};
  option (grpc.gateway.protoc_gen_openapiv2.options.openapiv2_operation) = {
    tags: "Решения"            // тег из idf/api/v1/openapi.proto
    summary: "…"
    operation_id: "RecordDecision"   // уникален во всём API
  };
}
```

- Имя: `VerbNoun` (`ListTrips`, `PublishVersion`). Request/Response уникальны для RPC (`buf lint STANDARD`).
- HTTP: ресурсы во множественном числе kebab-case; действие над ресурсом — `POST /…/{id}/<verb>` с `body: "*"`.
  Синтаксис `:verb` НЕ используется.
- Чтение — `GET` без тела; параметры фильтров — query (`?statuses=TRIP_STATUS_PLANNED&page.page_size=50`).
- Скачивание файла — ответ `google.api.HttpBody` с `buf:lint:ignore` комментариями (см. `DownloadVersionFile`).
- Изменяющие команды, которые клиент может повторить, принимают `idempotency_key` (UUID) в теле.
- Необязательная четвёртая опция `(idf.observability.v1.trace) = {critical: true, slow_threshold: {seconds: N}}`:
  `critical` — для решений, операций ТМС, публикации регламентов, рекомендаций; `slow_threshold` — если целевое
  время RPC (P-01…P-10) отличается от `tracing.default_slow_threshold` (2 с). Перечень размеченных RPC —
  [api-catalog.md](api-catalog.md#признаки-трассировки).
- Контракты консоли телеметрии (`idf/telemetry/v1`) используют свою опцию доступа `(idf.telemetry.v1.access)`
  и НЕ импортируют другие пакеты `idf/*`.

## Сообщения

- Поля snake_case; JSON-имена совпадают с proto-именами (гейтвей использует `UseProtoNames`).
- Поля ответа помечаются `(google.api.field_behavior) = OUTPUT_ONLY`; обязательные поля запроса —
  `REQUIRED` + правило PGV (`uuid`, `min_len`, `message.required`, `enum.not_in: [0]`).
- Идентификаторы — `string` с `(validate.rules).string.uuid = true`; внешние ID — `string` с `max_len`.
- Время — `google.protobuf.Timestamp` (UTC). Время из внешних систем в ответах — `idf.common.v1.SourceTime`.
  Во входящих интеграциях — строка ISO 8601 со смещением (сохраняется исходник).
- Календарные даты — `google.type.Date`.
- Enum: нулевое значение `<ENUM>_UNSPECIFIED = 0` никогда не используется как бизнес-значение.
  Каждое значение документировано комментарием.
- Пагинация: `idf.common.v1.PageRequest page = 1` в запросе, `idf.common.v1.PageResponse page` в ответе.
- Деньги, проценты — не используются. Вероятность — `double` в [0;1].
- Комментарий к каждому сообщению и неочевидному полю — на русском.

## Эволюция

- Номера полей не переиспользуются; удалённые — `reserved`.
- Breaking-изменения в `v1` запрещены после первой интеграции фронтенда: проверка
  `make -C core proto-breaking` в CI. Новая несовместимая версия → пакет `v2` рядом.
- Добавление значения enum — совместимо; потребители ОБЯЗАНЫ обрабатывать неизвестные значения как `UNSPECIFIED`.

## Генерация

```sh
make -C core proto-generate   # lint + format-check + buf generate + go build
```

Генерируются: `*.pb.go`, `*_grpc.pb.go`, `*.pb.gw.go` (gateway), `*.pb.validate.go` (PGV),
`gen/openapi/idf.swagger.json`. Сгенерированный код коммитится (сборка без buf).
