# Модель ошибок и каталог кодов

## Цепочка преобразования

```
domain/app: *apperr.Error{Kind, Code, Message, Fields, Metadata}
   │  grpcserver interceptor "errors"
   ▼
gRPC status: code(Kind) + errdetails.ErrorInfo{Reason: Code, Domain: "idf", Metadata: stringified}
                         + errdetails.BadRequest (для Fields)
   │  gateway errorHandler
   ▼
HTTP status(code, Reason) + JSON idf.api.v1.ErrorResponse
   {"error": {"code": "...", "message": "...", "details": {"fields": [...], "metadata": {...}}}, "request_id": "..."}
```

## Kind → gRPC → HTTP

| `apperr.Kind` | gRPC code | HTTP | Примечание |
| --- | --- | --- | --- |
| `KindInvalid` | `InvalidArgument` | 400 | `validation_failed` с `fields` или доменный код |
| `KindUnauthenticated` | `Unauthenticated` | 401 | Заголовок `WWW-Authenticate: Bearer` |
| `KindForbidden` | `PermissionDenied` | 403 | Только за роль/операцию, не за объект |
| `KindNotFound` | `NotFound` | 404 | В т. ч. объект вне области доступа (D-17) |
| `KindConflict` | `Aborted` | 409 | Конкурентный конфликт, повтор ключа, расхождение версии |
| `KindPrecondition` | `FailedPrecondition` | **409** | Гейтвей переопределяет стандартные 400 → 409 |
| `KindTooLarge` | `ResourceExhausted` + reason `payload_too_large` | **413** | Переопределение по reason |
| — (rate limit) | `ResourceExhausted` + reason `too_many_attempts` | 429 | |
| `KindUnavailable` | `Unavailable` | 503 | Зависимость недоступна; клиент МОЖЕТ повторить |
| `KindTimeout` | `DeadlineExceeded` | 504 | |
| `KindInternal` / прочее | `Internal` | 500 | Сообщение всегда «Внутренняя ошибка», детали в логе |

Сообщения (`message`) — на русском, без технических подробностей. `metadata` — только перечисленные ниже ключи.

## Общие коды

| Код | HTTP | Когда |
| --- | --- | --- |
| `validation_failed` | 400 | Нарушения полей (PGV или межполевые проверки use case). `details.fields[].code`: `required`, `invalid_format`, `too_long`, `too_short`, `out_of_range`, `not_allowed`, `invalid_time_format`, `unknown_field` |
| `unauthenticated` | 401 | Нет/неверный/истёкший токен |
| `permission_denied` | 403 | Роль не допускает RPC (FR-15) |
| `route_not_found` | 404 | Нет маршрута |
| `method_not_allowed` | 405 | |
| `payload_too_large` | 413 | Тело больше `http.body_limit_bytes` |
| `too_many_attempts` | 429 | Ограничение попыток входа |
| `internal` | 500 | |
| `dependency_unavailable` | 503 | Обязательная зависимость синхронного RPC недоступна. `metadata.dependency`: `postgres`, `s3`, `clickhouse`, `tms` |
| `deadline_exceeded` | 504 | |

## Коды модулей

### identity

| Код | Kind | Условие |
| --- | --- | --- |
| `invalid_credentials` | Unauthenticated | Неверный логин или пароль (одинаково для обоих случаев) |
| `user_disabled` | Forbidden | Учётная запись заблокирована |

### trip

| Код | Kind | Условие / metadata |
| --- | --- | --- |
| `trip_not_found` | NotFound | Нет рейса или он вне участков диспетчера |
| `visit_not_found` | NotFound | Нет посещения или оно не принадлежит рейсу из пути |
| `plan_version_not_found` | NotFound | |
| `snapshot_not_found` | NotFound | |
| `recipient_not_found` | NotFound | |
| `desk_not_accessible` | Forbidden | Фильтр `desk_id`, не входящий в участки диспетчера |

Ошибки элементов входящих пакетов (не HTTP-ошибки, а `ItemError` в ответе): `invalid_time_format`,
`unknown_desk`, `duplicate_visit_sequence`, `sequence_gap`, `duplicate_external_visit_id`,
`revision_content_mismatch`, `unknown_trip`, `unknown_visit`, `position_before_trip_start`.

### forecast

| Код | Kind | Условие |
| --- | --- | --- |
| `trip_not_found` | NotFound | |
| `visit_not_found` | NotFound | |
| `prediction_not_found` | NotFound | Только фасад (`GetPrediction`, `GetCurrentPredictionAt`); в API не выходит — трассировка показывает пустой прогноз |
| `forecast_not_applicable` | Precondition | `RefreshTripForecast` для рейса `COMPLETED`/`CANCELLED` или без ожидаемых посещений |

### monitoring

| Код | Kind | Условие |
| --- | --- | --- |
| `situation_not_found` | NotFound | Нет ситуации или её участок недоступен |
| `desk_not_accessible` | Forbidden | Фильтр по чужому участку |

### regulation

| Код | Kind | Условие / metadata |
| --- | --- | --- |
| `regulation_document_not_found` | NotFound | |
| `regulation_version_not_found` | NotFound | Нет версии, другая `document_id`, или диспетчер запрашивает не PUBLISHED |
| `regulation_issue_not_found` | NotFound | |
| `recipient_not_found` | NotFound | При создании документа |
| `version_label_taken` | Conflict | `label` уже есть у документа; `metadata.version_id` |
| `unsupported_format` | Invalid | Формат не в `regulation.allowed_formats` |
| `file_signature_mismatch` | Invalid | Сигнатура содержимого не соответствует `format` (PDF: `%PDF-`; DOCX: ZIP + `word/document.xml`; XML: парсится без DTD) |
| `effective_period_invalid` | Invalid | `effective_to < effective_from` |
| `version_invalid_state` | Precondition | Переход не разрешён; `metadata.current_status` |
| `effective_period_overlap` | Conflict | Пересечение с опубликованной версией, которое нельзя закрыть автоматически; `metadata.conflicting_version_id` |
| `index_attempts_exhausted` | Precondition | `attempt >= regulation.max_index_attempts` |
| `issue_already_resolved` | Precondition | |
| `dependency_unavailable` | Unavailable | S3 недоступен при загрузке/скачивании; `metadata.dependency = s3` |

### advisory

| Код | Kind | Условие |
| --- | --- | --- |
| `situation_not_found` | NotFound | |
| `recommendation_not_found` | NotFound | |
| `recipient_not_found` | NotFound | |
| `situation_closed` | Precondition | Рекомендация для `CLOSED` ситуации |

Недоступность RAG **не является ошибкой API**: результат сохраняется со статусом `UNAVAILABLE` (R-06).

### decision

| Код | Kind | Условие / metadata |
| --- | --- | --- |
| `situation_not_found` | NotFound | |
| `decision_not_found` | NotFound | |
| `operation_not_found` | NotFound | |
| `recommendation_not_found` | NotFound | Указан `recommendation_id`, которого нет |
| `recommendation_situation_mismatch` | Invalid | Рекомендация другой ситуации (`fields: recommendation_id`) |
| `decision_parameters_mismatch` | Invalid | `kind` не соответствует варианту `parameters` (`fields: parameters`) |
| `plan_change_invalid` | Invalid | Посещение не из рейса, `new_sequence` вне диапазона, повтор `visit_id` (`fields`) |
| `reschedule_window_invalid` | Invalid | `start >= end` или `start <= now` |
| `idempotency_key_reused` | Conflict | Тот же ключ с другим содержимым; `metadata.decision_id` |
| `plan_version_conflict` | Conflict | `plan_version` ≠ текущей; `metadata.current_plan_version` |
| `situation_closed` | Precondition | Ситуация `CLOSED` |
| `visit_not_actionable` | Precondition | Посещение `COMPLETED`/`SKIPPED`/`CANCELLED` или рейс завершён/отменён |
| `operation_in_progress` | Precondition | По посещению уже есть нетерминальная операция того же вида; `metadata.operation_id` |
| `reschedule_insufficient_data` | Precondition | Нет `reception_point_code` получателя и т. п.; `metadata.missing_fields: [..]` (FR-11) |
| `operation_not_reconcilable` | Precondition | Сверка операции в `PREPARED` или терминальном состоянии |
| `dependency_unavailable` | Unavailable | Ручная сверка при недоступной ТМС; `metadata.dependency = tms` |

### analytics

| Код | Kind | Условие |
| --- | --- | --- |
| `period_invalid` | Invalid | `from > to` |
| `period_too_long` | Invalid | Длина > `analytics.max_period_days` |
| `dependency_unavailable` | Unavailable | ClickHouse недоступен; `metadata.dependency = clickhouse` |
