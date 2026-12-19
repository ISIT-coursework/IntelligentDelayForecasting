# core — спецификация для агентов-исполнителей

Этот каталог — **нормативная** спецификация backend-монолита `core` (Go) и веб-приложения диспетчера и
аналитика (раздел [07-frontend/](07-frontend/README.md), код — `core/typescript`). Он написан для
агентов и разработчиков, которые реализуют код. Документы для людей верхнего уровня —
в [`../`](../README.md).

Слова **ДОЛЖЕН / НЕЛЬЗЯ / МОЖНО** используются в смысле RFC 2119. Если реализация
расходится с документом — меняется документ (в том же PR) или реализация. Молчаливых
расхождений не бывает.

## Источники истины (по убыванию приоритета)

1. Proto-контракты: [`core/contracts/proto/idf`](../../contracts/proto/idf) — API, события, политики доступа.
2. Внешние контракты: [`core/contracts/external`](../../contracts/external) (ТМС), OpenAPI ML/RAG в `ml-rag/*/openapi.json`.
3. Этот каталог.
4. ТЗ и требования: `sprint 2/3.2-technical-specification.md`, `sprint 2/sources/3.1-requirements.md`.

Коды требований (FR-xx, R-xx, P-xx, IF-xx, IM-xx, S-xx, U-xx) — из ТЗ и раздела 3.1. Сводная
трассировка — [05-delivery/traceability.md](05-delivery/traceability.md).

## Порядок чтения

| Шаг | Документ | Зачем |
| --- | --- | --- |
| 1 | [00-conventions/glossary.md](00-conventions/glossary.md) | Единый язык: термин ↔ тип ↔ таблица |
| 2 | [01-system/decisions.md](01-system/decisions.md) | Принятые архитектурные решения (ADR) |
| 3 | [01-system/module-map.md](01-system/module-map.md) | Модули, владение данными, связи |
| 4 | [00-conventions/layering.md](00-conventions/layering.md) | Слои и правила импорта |
| 5 | [01-system/repository-layout.md](01-system/repository-layout.md) | Точное дерево каталогов |
| 6 | [02-contracts/](02-contracts/) | Гейтвей, ошибки, события, внешние интеграции |
| 7 | [03-domain/](03-domain/) | Спецификация модуля, который реализуете |
| 8 | [04-infrastructure/](04-infrastructure/) | БД, outbox/inbox, фоновые задачи, безопасность |
| 9 | [05-delivery/implementation-plan.md](05-delivery/implementation-plan.md) | Что делать и в каком порядке |
| 10 | [04-infrastructure/tracing.md](04-infrastructure/tracing.md) → [06-telemetry-module/](06-telemetry-module/README.md) | Трассировка в core и модуль приоритизации телеметрии (ВКР) |
| 11 | [07-frontend/](07-frontend/README.md) | Веб-приложение (`core/typescript`): стек, экраны, клиент API, тесты |

## Состав

```
agents/
├── README.md
├── 00-conventions/
│   ├── glossary.md            единый язык
│   ├── layering.md            clean architecture, правила импорта, шаблон модуля
│   ├── go-style.md            стиль Go-кода, ошибки, время, ID, логирование
│   ├── testing.md             обязательные тесты по слоям
│   ├── linting.md             линтеры Go, buf, фронтенда; версии инструментов
│   └── ci.md                  пайплайн: проверки → сборка; требования к приложениям и Dockerfile
├── 01-system/
│   ├── decisions.md           ADR: почему так, а не иначе
│   ├── module-map.md          модули, таблицы, фасады, события
│   ├── repository-layout.md   дерево core/
│   └── runtime.md             процесс, подкоманды, конфигурация, старт/остановка
├── 02-contracts/
│   ├── proto-guidelines.md    как менять контракты
│   ├── api-gateway.md         gRPC-сервер, интерсепторы, grpc-gateway
│   ├── api-catalog.md         RPC → HTTP → роли → use case
│   ├── error-catalog.md       модель ошибок и все коды
│   ├── events.md              Kafka: топики, ключи, конверт, гарантии
│   └── external-integrations.md  ТМС, телематика, ML, RAG, индексация, S3, мессенджер
├── 03-domain/
│   ├── identity.md  trip.md  forecast.md  monitoring.md  regulation.md
│   ├── advisory.md  decision.md  analytics.md  audit-notification.md
├── 04-infrastructure/
│   ├── postgres.md                 схема БД по модулям
│   ├── transactions-outbox-inbox.md
│   ├── background-jobs.md          воркеры и расписания
│   ├── clickhouse-peerdb.md
│   ├── object-storage.md
│   ├── security.md
│   ├── observability.md
│   ├── tracing.md                  OpenTelemetry: спаны, контекст, границы трассировок, атрибуты
│   ├── telemetry-pipeline.md       Collector, ClickHouse otel, Prometheus, Grafana, стенд ВКР
│   └── deployment.md
├── 05-delivery/
│   ├── implementation-plan.md      этапы и критерии готовности
│   ├── traceability.md             требование → модуль → тест
│   └── open-questions.md           нерешённые вопросы и временные допущения
├── 06-telemetry-module/            модуль приоритизации и вытеснения телеметрии (ВКР)
│   ├── README.md                   границы, состав, раскладка core/telemetry, требования НИР
│   ├── processor-design.md         процессор priority: структуры, алгоритм, метрики
│   ├── rules-and-config.md         RuleSet, проверка, правила КГП, применение, ocb
│   ├── control-plane.md            telemetry-console: API, UI, хранилище
│   └── verification.md             тесты, бенчмарки, эксперимент С1–С4
└── 07-frontend/                    веб-приложение диспетчера и аналитика (core/typescript)
    ├── README.md                   источники истины, золотые правила, DoD фронтенда
    ├── decisions.md                стек и ADR F-xx
    ├── workspace-layout.md         дерево core/typescript, скрипты, сборка, образы
    ├── architecture.md             FSD, MobX, маршруты, опрос
    ├── api-client.md               генерация из Swagger, рантайм, ошибки, файлы
    ├── auth-and-access.md          сеанс, роли, 401/403/404
    ├── screens.md                  каталог экранов
    ├── ui-texts-and-states.md      тексты статусов и ошибок, форматы, доступность
    ├── testing.md                  обязательные тесты фронтенда
    └── implementation-plan.md      трек Ф
```

## Золотые правила

1. **Контракт первичен.** Новый RPC/поле/событие сначала появляется в proto, проходит
   `make -C core proto-lint`, затем реализуется. Сгенерированный код (`golang/gen/`) руками не правится.
2. **Каждый RPC имеет `(idf.access.v1.access)`.** Без неё процесс не стартует.
3. **Доступ к объекту проверяется в прикладном слое**, а не в транспорте. Объект вне области
   доступа → `*_not_found` (404), запрещённая для роли операция → `permission_denied` (403).
4. **Состояние + outbox — в одной транзакции PostgreSQL.** Сетевые вызовы — только вне транзакции.
5. **Время — только через `clock.Clock`, идентификаторы — только через `idgen`** (UUIDv7). В БД — `timestamptz` в UTC.
6. **Вероятность ≠ ETA.** Нигде не вычислять время прибытия или минуты опоздания из `delay_probability`.
7. **Изменяющий запрос в ТМС не повторяется при неизвестном исходе** — только сверка.
8. **RAG и рекомендации не имеют прав на изменение ТМС** (IM-07): модуль `advisory` не импортирует ТМС-клиент.
9. **Секреты не логируются и не попадают в репозиторий** (IM-03, IM-10).
10. Нет документа — нет поведения: если нужного правила нет, добавьте его в спецификацию в том же изменении
    и отметьте в [open-questions.md](05-delivery/open-questions.md), если решение предварительное.
11. **Контекст трассировки не теряется**: логирование только с ctx, новый асинхронный переход — по правилу
    продолжения, новые спаны — в каталог [tracing.md](04-infrastructure/tracing.md); статус ERROR — только для сбоев.

## Определение готовности (DoD) для любой задачи

- [ ] Контракты обновлены, `make -C core proto-generate` проходит без изменений в чужих файлах.
- [ ] `make -C core lint test proto-check` проходит локально (то же выполняет CI, [ci.md](00-conventions/ci.md)).
- [ ] Обязательные тесты из [testing.md](00-conventions/testing.md) для затронутых слоёв написаны и проходят.
- [ ] Новые коды ошибок внесены в [error-catalog.md](02-contracts/error-catalog.md).
- [ ] Новые таблицы/колонки — миграция goose + раздел в [postgres.md](04-infrastructure/postgres.md).
- [ ] Новые параметры конфигурации — в `configs/config.example.yaml` и [runtime.md](01-system/runtime.md) (S-06).
- [ ] Строка в [traceability.md](05-delivery/traceability.md) обновлена для покрытых требований.
- [ ] Новые спаны, атрибуты и границы трассировок внесены в [tracing.md](04-infrastructure/tracing.md); тест со `SpanRecorder`.
- [ ] Изменение контракта, видимое в интерфейсе, — `yarn api:generate` в `core/typescript` в том же PR; задачи фронтенда
      закрываются по [DoD 07-frontend](07-frontend/README.md#определение-готовности-dod-для-задачи-фронтенда).
