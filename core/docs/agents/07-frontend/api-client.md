# Клиент API

## 1. Генерация (F-07)

```mermaid
flowchart LR
  P[core/contracts/proto] -->|make -C core proto-generate| S1[core/golang/gen/openapi/idf.swagger.json]
  S1 -->|yarn api:generate| G1[libs/api/src/gen]
  G1 --> R[libs/api/src/http — рантайм]
  R --> W[apps/web]
```

- `libs/api/scripts/generate.mjs` запускает `swagger-typescript-api`: типы
  (`data-contracts.ts`) и класс `Api` с методами по `operationId` (`AuthService_Login` → метод клиента).
- Генератор вызывается с собственным `HttpClient` из `libs/api/src/http` (параметр `customFetch` или шаблон) —
  сгенерированный код не содержит логики авторизации и ошибок.
- Сгенерированные файлы помечены `// Code generated … DO NOT EDIT.`, исключены из ESLint и Prettier, лежат в git.
- Порядок при изменении контракта: proto → `make -C core proto-generate` → `yarn api:generate` → правка
  фронтенда — всё в одном PR. CI проверяет `yarn api:check` ([ci.md](../00-conventions/ci.md)).

## 2. Правила JSON гейтвея

Гейтвей настроен так ([api-gateway.md](../02-contracts/api-gateway.md)): `UseProtoNames: true`,
`EmitUnpopulated: false`, `DiscardUnknown: false`, `enums_as_ints=false`. Отсюда правила клиента:

| Правило | Следствие во фронтенде |
| --- | --- |
| Имена полей — `snake_case`, как в proto | Поля не переименовываются в camelCase; типы берутся из генератора как есть |
| Нулевые значения не передаются (`false`, `0`, `""`, `[]`, enum `*_UNSPECIFIED`) | Отсутствующее поле = нулевое значение. Читать через `?? false`, `?? 0`, `?? []`; нельзя трактовать отсутствие как «нет данных», если в proto нет отдельного признака |
| Неизвестное поле в запросе → 400 | Тело запроса собирается явно из полей формы; spread объектов UI в запрос НЕЛЬЗЯ |
| `int64` / `uint64` — строки | `plan_version` и др. хранятся и отправляются строкой, сравниваются через `===`; арифметика (если нужна) — только через `BigInt` |
| Enum — строки (`OPERATION_STATE_UNKNOWN`) | Отображение — только через таблицы [ui-texts-and-states.md](ui-texts-and-states.md) с исчерпывающим `switch` |
| `google.protobuf.Timestamp` — RFC 3339 в UTC | Парсинг `dayjs.utc(value)`; отправка — `toISOString()` |
| `google.type.Date` — объект `{year, month, day}` | Конвертеры `toProtoDate(Dayjs)` / `fromProtoDate()` в `shared/lib/time` |
| `google.protobuf.Duration` — строка `"1.5s"` | Парсер в `shared/lib/time` |
| `bytes` — base64 | Загрузка файла: `FileReader` → base64 (§5) |
| Пагинация — `page.page_size`, `page.page_token` в query; ответ `page.next_page_token` | §6 |

## 3. HTTP-рантайм (`libs/api/src/http`)

`createApiClient({ baseUrl, getToken, onUnauthenticated })` возвращает экземпляр `Api`. Каждый запрос:

1. Добавляет `Authorization: Bearer <token>` (если токен есть) и `X-Request-ID` (UUIDv7, генерируется
   на клиенте — по нему запрос находится в журналах и трассировке core).
2. Передаёт `AbortSignal` вызывающего (`AsyncResource` отменяет устаревшие запросы).
3. Применяет клиентский тайм-аут: 10 с по умолчанию; 20 с для `CreateRecommendation` и `AskRegulations`;
   30 с для `UploadVersion` (сервер — [runtime.md](../01-system/runtime.md) `http.request_timeouts`).
4. Ответ 2xx → данные. Иначе → `ApiError` (§4). Тело не-JSON (прокси, 502) → `ApiError` с кодом
   `network_error` / `bad_gateway`.
5. 401 → `onUnauthenticated()`: сеанс очищается, переход на `/login?next=…` ([auth-and-access.md](auth-and-access.md)).

Повторы (retry) в рантайме **не делаются автоматически**: изменяющие запросы повторяет только пользователь
(или модель действия с тем же ключом идемпотентности), читающие — опрос.

## 4. Ошибки

```ts
class ApiError extends Error {
  status: number;            // HTTP-статус; 0 — сеть недоступна, отмена — AbortError, не ApiError
  code: string;              // error.code из ErrorResponse или network_error / bad_gateway / timeout
  message: string;           // error.message (на русском, от сервера) — показывается как есть
  fields: FieldViolation[];  // details.fields: { field, code, description }
  metadata: Record<string, string>;
  requestId?: string;        // request_id тела или заголовок X-Request-ID
}
```

- Формат тела — `idf.api.v1.ErrorResponse` ([error-catalog.md](../02-contracts/error-catalog.md)).
- Предикаты: `isApiError(e, 'plan_version_conflict')`, `isNotFound(e)`, `isForbidden(e)`.
- `metadata` значения — строки (`current_plan_version: "7"`); преобразование — в модели действия.
- Где и каким текстом показывается каждый код — [ui-texts-and-states.md](ui-texts-and-states.md) §3.
  Сообщение сервера (`message`) МОЖНО показывать, если для кода нет своего текста.

## 5. Файлы

| Действие | RPC | Реализация |
| --- | --- | --- |
| Загрузка версии регламента | `POST /v1/regulations/{document_id}/versions` | Проверка на клиенте: размер ≤ 10 МиБ (`regulation.max_file_bytes`), формат из `regulation.allowed_formats` (PDF, DOCX, XML, Markdown) по расширению; чтение в base64; тело JSON: `label`, `effective_from`, `effective_to?`, `file_name`, `format` (`DOCUMENT_FORMAT_*`), `content`, `notes?`. Окончательную проверку сигнатуры делает сервер (`file_signature_mismatch`). Индикатор «Загрузка…» до ответа |
| Скачивание оригинала | `GET …/versions/{version_id}/file` (`google.api.HttpBody`) | `fetch` с `Authorization` → `Blob` → `URL.createObjectURL` → `<a download>`; имя — из `Content-Disposition`. Ссылка на URL API напрямую НЕЛЬЗЯ (нужен заголовок авторизации) |

## 6. Пагинация

- Курсорная: `ListPage<T>` в `shared/lib/async-resource` хранит элементы, `next_page_token` и фильтры.
- Смена фильтра сбрасывает курсор и список (курсор действителен только с теми же фильтрами).
- Кнопка «Показать ещё» (а не бесконечная прокрутка) — доступна с клавиатуры (U-08).
- `page_size` по умолчанию 50, максимум 200.

## 7. Подмена API в тестах (`libs/api/src/msw`)

- Фабрики данных на сгенерированных типах: `makeSituation(overrides)`, `makeSituationCard(…)`,
  `makeOperation({ state: 'OPERATION_STATE_UNKNOWN' })` — значения по умолчанию валидны по proto.
- Обработчики: `handlers.situations.list(items)`, `handlers.situations.card(card)`,
  `handlers.error('POST', '/v1/situations/:id/decisions', 409, 'plan_version_conflict', { current_plan_version: '8' })`.
- Путь и метод обработчика берутся из Swagger (тип пути проверяется компилятором), чтобы смена маршрута в
  proto ломала тест, а не проходила незаметно.
- Обработчик без совпадения → тест падает (`onUnhandledRequest: 'error'`).

Правила тестов — [testing.md](testing.md).
