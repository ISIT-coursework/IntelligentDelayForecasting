# 7. Контракты и API

## Контракт первичен

Любой метод API, событие или правило доступа сначала описывается в protobuf и только потом реализуется.

```mermaid
flowchart LR
  P[contracts/proto/idf/**/*.proto] -->|buf generate| G1[gen/go: сообщения и gRPC]
  P --> G2[gen/go: HTTP-гейтвей]
  P --> G3[gen/go: валидация]
  P --> G4[gen/openapi/idf.swagger.json]
  G1 & G2 & G3 --> APP[core]
  G4 -->|/swagger| UI[Swagger UI]
  G4 -->|yarn api:generate| TS[core/typescript: клиент API веб-приложения]
```

| Пакет | Содержание |
| --- | --- |
| `idf/access/v1` | Роли и опция доступа для каждого RPC |
| `idf/api/v1` | Единый формат ошибки, метаданные OpenAPI |
| `idf/common/v1` | Пагинация, время источника, окно времени, актуальность данных |
| `idf/identity/v1` | Вход, выход, текущий пользователь |
| `idf/trip/v1` | Рейсы, версии плана, позиции, снимки, получатели |
| `idf/forecast/v1` | Прогноз рейса и посещений, обновление прогноза |
| `idf/monitoring/v1` | Очередь ситуаций и карточка |
| `idf/regulation/v1` | Регламенты: документы, версии, файлы, публикация, проблемы |
| `idf/advisory/v1` | Рекомендации, вопросы и поиск по регламентам |
| `idf/decision/v1` | Решения, операции ТМС, сверка, трассировка |
| `idf/analytics/v1` | Отчёты |
| `idf/integration/v1` | Входящий API для ТМС и телематики |
| `idf/events/v1` | Конверт и содержимое всех событий Kafka |
| `idf/observability/v1` | Опция трассировки RPC: критичность и порог «медленно» |
| `idf/telemetry/v1` | API консоли правил телеметрии; генерируется в отдельный модуль `core/telemetry` |

Исходящий обмен с ТМС описан отдельно в OpenAPI 3: [`contracts/external/tms-outbound.openapi.yaml`](../contracts/external/tms-outbound.openapi.yaml).

## Команды

```bash
make -C core proto-lint
```

```bash
make -C core proto-generate
```

```bash
make -C core proto-breaking
```

`proto-generate` прогоняет линт, удаляет старый код, генерирует новый, обновляет `go.mod` и собирает модуль.
Сгенерированный код в `golang/gen/` руками не правится. Нужен установленный `buf`; сторонние proto
(googleapis, protoc-gen-validate, openapiv2) лежат в `contracts/vendor` и работают без сети.

## Проверки и CI

Каждый pull request проходит два этапа: сначала линтеры и юнит-тесты бэкенда и фронтенда (параллельно), затем
сборка Docker-образов. Из `main` образы публикуются в GitHub Container Registry.

```mermaid
flowchart LR
  be[Бэкенд: контракты, линтеры Go, юнит-тесты] --> b[Сборка образов]
  fe[Фронтенд: линтеры, юнит-тесты] --> b
```

Те же проверки локально:

```bash
make -C core tools lint test proto-check
```

Подробно — [agents/00-conventions/ci.md](agents/00-conventions/ci.md), правила линтеров —
[agents/00-conventions/linting.md](agents/00-conventions/linting.md).

## Как вызывать API

HTTP/JSON на порту 8080, gRPC на 9090. Все пути начинаются с `/v1/`. Имена полей JSON — как в proto (`snake_case`).

```bash
curl -s -X POST http://localhost:8080/v1/auth/login -d '{"login":"dispatcher1","password":"..."}'
```

Ответ содержит `access_token`; дальше он передаётся в заголовке:

```bash
curl -s http://localhost:8080/v1/situations?page.page_size=20 -H "Authorization: Bearer idfs_..."
```

Интеграции (ТМС, телематика) используют API-ключ с префиксом `idfk_` в том же заголовке.

### Основные группы маршрутов

| Группа | Примеры | Кто вызывает |
| --- | --- | --- |
| Аутентификация | `POST /v1/auth/login`, `GET /v1/auth/me` | пользователи |
| Рейсы | `GET /v1/trips`, `GET /v1/trips/{trip_id}/forecast` | диспетчер, аналитик |
| Ситуации | `GET /v1/situations`, `GET /v1/situations/{situation_id}` | диспетчер, аналитик |
| Рекомендации | `POST /v1/situations/{situation_id}/recommendations`, `POST /v1/regulation-answers` | диспетчер (вопросы — и аналитик) |
| Решения | `POST /v1/situations/{situation_id}/decisions`, `GET /v1/decisions/{decision_id}/trace` | диспетчер |
| Операции ТМС | `GET /v1/tms-operations/{operation_id}`, `POST …/reconcile` | диспетчер |
| Регламенты | `POST /v1/regulations/{document_id}/versions`, `POST …/publish` | аналитик |
| Аналитика | `GET /v1/analytics/delay-overview` | аналитик |
| Интеграции | `POST /v1/integrations/tms/trip-plans`, `POST /v1/integrations/telematics/positions` | ТМС, телематика |

Полный каталог (44 маршрута, роли, сценарии) — [agents/02-contracts/api-catalog.md](agents/02-contracts/api-catalog.md);
интерактивно — Swagger UI по адресу `/swagger/`.

## Ошибки

Любая ошибка — единый JSON:

```json
{
  "error": {
    "code": "plan_version_conflict",
    "message": "План рейса изменился, примите решение заново",
    "details": {"metadata": {"current_plan_version": 7}}
  },
  "request_id": "0193…"
}
```

`code` — стабильный машинный код, `message` — текст для человека. Основные HTTP-статусы: 400 — ошибка
валидации (поля в `details.fields`), 401 — нет или неверный токен, 403 — операция запрещена роли,
404 — объект не найден или вне области доступа, 409 — конфликт состояния или версии, 503 — внешняя
зависимость недоступна. Каталог кодов — [agents/02-contracts/error-catalog.md](agents/02-contracts/error-catalog.md).

## Изменение контрактов

- Поля и методы только добавляются; удалённые номера полей резервируются (`reserved`).
- Ломающие изменения — новая версия пакета (`v2`). `make proto-breaking` проверяет совместимость с `main`.
- У каждого нового RPC обязательно правило доступа, HTTP-маршрут и ограничения валидации.

Правила — [agents/02-contracts/proto-guidelines.md](agents/02-contracts/proto-guidelines.md).
