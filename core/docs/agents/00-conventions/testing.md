# Тестирование

S-02 требует три отдельных набора автопроверок: **импорт рейсов, расчёт прогноза, обмен с ТМС**.
Они реализуются как e2e-наборы (см. ниже) и запускаются отдельными целями Makefile.

## Уровни и обязательность

| Уровень | Где | Инструменты | Обязательно для |
| --- | --- | --- | --- |
| Unit: domain | `domain/*_test.go` | `testing`, table-driven | Каждый инвариант и каждый переход машины состояний (включая запрещённые) |
| Unit: app | `app/*_test.go` | фейки портов (ручные, в `app/fakes_test.go`) | Каждый use case: успех, каждая ошибка из спецификации модуля, проверка области доступа |
| Integration: postgres | `adapters/postgres/*_test.go`, build tag `integration` | testcontainers PostgreSQL 17 + миграции | Каждый метод репозитория; блокировки и UNIQUE-ограничения |
| Integration: внешние клиенты | `adapters/<ext>/*_test.go` | `httptest.Server` с записанными ответами | Маппинг всех статусов (2xx, 4xx, 5xx, тайм-аут) |
| Contract: transport | `transport/grpc/*_test.go` | bufconn + реальные интерсепторы, фейковые use case | Маппинг proto↔DTO, коды ошибок, политика доступа |
| Architecture | `internal/bootstrap/architecture_test.go` | `go/packages` | Матрица импорта из [layering.md](layering.md) |
| Access policy | `internal/platform/grpcserver/access_test.go` | реестр protoregistry | Каждый RPC имеет правило; REQUIRED ⇒ roles не пусто |
| E2E | `core/golang/test/e2e/...`, build tag `e2e` | docker compose стенд + симулятор ТМС (или `httptest`-фейк) + фейк ML/RAG | Сценарии ниже |

## Обязательные e2e-наборы

| Набор | Цель Makefile | Сценарии (из ТЗ 3.2.7) |
| --- | --- | --- |
| `e2e/import` | `make test-e2e-import` | Импорт 1000 рейсов ≤ 120 с (P-08); повтор пакета — 0 новых рейсов (FR-01); устаревшая ревизия → STALE; одинаковые адреса — разные посещения (FR-02); неверная структура → `validation_failed` (IF-06) |
| `e2e/forecast` | `make test-e2e-forecast` | Снимок → запрос → результат → CURRENT; поздний результат старого снимка → REJECTED_STALE; вероятность 1.2 → REJECTED_INVALID (IM-08); ML недоступен → карточка доступна, availability=UNAVAILABLE (R-05); совпадение вероятностей с эталоном ≤ 1e-6 (FR-03) |
| `e2e/tms` | `make test-e2e-tms` | Три повтора RecordDecision с одним ключом → 1 внешний запрос (R-03); конфликт версии плана → 409; тайм-аут после отправки → UNKNOWN, без повтора до сверки (R-02); рестарт процесса с SENDING → сверка (R-08); повтор callback с тем же event_id → 1 переход (R-04); слот только из CONFIRMED (IF-07) |

Дополнительно (не входят в S-02, но обязательны до приёмки): `e2e/access` — все запрещённые операции
из матрицы [security.md](../04-infrastructure/security.md) возвращают 403/404 (IM-04, FR-15);
`e2e/regulation` — сбой индексации новой версии не затрагивает опубликованную (R-10).

`e2e/scale` (D-28): два экземпляра роли `api` и два `worker` на одной БД — inline-отправка и `tms_dispatcher`
не отправляют одну операцию дважды; рестарт одного экземпляра во время отправки другого не переводит её в UNKNOWN;
лимит попыток входа общий; outbox публикует каждое событие один раз в порядке ключа.

Трассировка: тесты [tracing.md](../04-infrastructure/tracing.md) §12 обязательны с этапа 1; e2e-наборы запускаются
со `SpanRecorder` и проверкой запрещённых атрибутов. Тесты модуля приоритизации —
[06-telemetry-module/verification.md](../06-telemetry-module/verification.md).

## Правила

- Тесты не ходят в интернет. ML/RAG/ТМС — фейки (`httptest`) или симулятор на стенде.
- Время в тестах — `clock.Fake`; идентификаторы — детерминированный `xid.Sequence`.
- Ожидание асинхронных реакций в e2e — опрос с тайм-аутом (`require.Eventually`, ≤ 10 с), не `time.Sleep`.
- Фикстуры — в `test/testdata/`; синтетические данные (S-07) генерируются командой `core import demo`.
- Тест, воспроизводящий баг, добавляется до исправления.
- Покрытие не является целью; целью является покрытие каждого правила из спецификации модуля.

## Цели Makefile (добавляются при реализации)

```
make test               # unit + contract + architecture
make test-integration   # + testcontainers (tag integration)
make test-e2e-import | test-e2e-forecast | test-e2e-tms | test-e2e   # tag e2e, требует стенда
```
