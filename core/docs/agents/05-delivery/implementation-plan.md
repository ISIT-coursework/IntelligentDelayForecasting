# План реализации

Порядок следует ТЗ 3.2.6: сначала вертикальный сценарий с имитацией ТМС и фиксированным прогнозом,
затем реальные ML/RAG. Каждый этап завершается зелёными тестами из его критериев. Этап N+1 не начинается,
пока критерии этапа N не выполнены (можно параллелить задачи внутри этапа).

## Этап 0. Контракты — ✅ выполнено

- [x] proto `idf/*/v1`, политика доступа, события, OpenAPI исходящего обмена с ТМС.
- [x] `buf lint` STANDARD, генерация Go/gateway/validate/OpenAPI, сборка модуля.
- [x] Линтеры (`core/.golangci.yml`), закреплённые версии инструментов, CI: проверки → сборка ([ci.md](../00-conventions/ci.md)).

## Этап 1. Платформа

| Задача | Пакеты | Критерий готовности |
| --- | --- | --- |
| 1.1 Конфигурация, логгер, buildinfo, `core version` | `platform/config,logger,buildinfo`, `cmd/core` | Пример конфига загружается; env переопределяет; секреты маскируются в логе (тест) |
| 1.2 xid, clock, civil, timeparse, apperr, authctx | `platform/*` | Unit-тесты: UUIDv7 монотонны; время без смещения отклоняется |
| 1.3 PostgreSQL, tx, миграции platform+identity | `platform/postgres,tx`, `migrations` | `core migrate up` на testcontainers; повтор при `40001` |
| 1.4 grpcserver: интерсепторы, реестр политик | `platform/grpcserver` | Тест: все RPC имеют правило; 401/403/400 по сценариям |
| 1.5 gateway: mux, chi, swagger, health | `platform/gateway,health` | HTTP `GET /v1/auth/me` без токена → 401 JSON `ErrorResponse`; неизвестное поле → 400 |
| 1.6 outbox, inbox, kafka (producer, consumer group, DLQ) | `platform/outbox,inbox,kafka` | Интеграционный тест с Kafka: событие из tx доставлено один раз в обработчик при повторной доставке |
| 1.7 bootstrap, runner, graceful shutdown, роли `serve --role api\|worker\|all` | `internal/bootstrap` | `core serve` стартует/останавливается ≤ shutdown.timeout; роль `api` не запускает задач, `worker` — не регистрирует API; architecture_test зелёный |

## Этап 2. Identity

Логин/логаут/профиль, CLI `admin`, аутентификатор сеансов и ключей. Критерий: тесты identity.md; e2e — вход
диспетчера, вызов с ключом ТМС на пользовательский RPC → 403.

## Этап 3. Trip (импорт) — набор S-02 «импорт»

Миграции trip; `IngestTripPlans`, `IngestVisitEvents`, `IngestPositions`; снимки; чтение (`TripService`);
CLI `import trips`, `import demo`. Критерий: `make test-e2e-import` (P-08, FR-01, FR-02, R-04, IF-06).

## Этап 4. Forecast с фиктивной моделью

Миграции; `OnSnapshotCreated`, `AcceptPredictionResult`, `ExpireRequests`, `GetTripForecast`, `RefreshTripForecast`;
мост `http_bridge` к **фейковому** ML (`httptest`, фиксированные ответы, маркировка «имитация» в `model_version=stub-*`
и отдельный `accepted_model_versions` в тестовом конфиге). Критерий: `make test-e2e-forecast` без сравнения с эталоном.

## Этап 5. Monitoring

Ситуации, правила, consumers, `situation_rescorer`, `ListSituations`, `GetSituationCard` (без advisory/decision
частей — пустые). Критерий: тесты monitoring.md; P-01/P-02 на 200 активных рейсах × 5 точек.

## Этап 6. Decision + симулятор ТМС — набор S-02 «обмен с ТМС»

Миграции; `RecordDecision`, `Dispatch`, `Reconcile`, `ApplyOperationUpdates`, `ExpireSendingLeases`, чтение,
`GetDecisionTrace` (без рекомендации); адаптер `tms` по `tms-outbound.openapi.yaml`. Для тестов — `httptest`-фейк ТМС
с управляемыми сбоями (тайм-аут после приёма, 503, 404 на lookup). Критерий: `make test-e2e-tms`
(R-02, R-03, R-04, R-08, IF-04, IF-05, IF-07). **Это завершает вертикальный сценарий ТЗ 3.2.6.**

## Этап 7. Regulation

Миграции; S3-адаптер; полный жизненный цикл версий; события индексации; `index_watchdog`, `object_gc`;
фейковый indexer в тестах (consumer index-requests → index-results). Критерий: тесты regulation.md, `e2e/regulation` (R-10).

## Этап 8. Advisory

RAG-адаптер по `ml-rag/RegulationsRAG/openapi.json`; `CreateRecommendation`, `AskRegulations`, `SearchRegulations`;
проверка ссылок; issues. Карточка ситуации и трассировка дополняются рекомендацией. Критерий: тесты advisory.md;
P-04 на реальном RAG (локальный режим без LLM — `SEARCH_ONLY`).

## Этап 9. Реальные ML и RAG

`forecast.mode=http_bridge` с реальным `prediction`; эталонная проверка FR-03 (классы совпадают, |Δp| ≤ 1e-6 на
фиксированной выборке `ml-rag/TruckDelayPrediction/examples`). Прогон 30 ситуаций для FR-08 (≥ 25 корректных, 5/5 отказов).

## Этап 10. Analytics и PeerDB

Публикация, mirror, views, `AnalyticsService`. Критерий: P-10 на контрольном наборе; `data_as_of` отображается.

## Этап 11. Эксплуатация

deploy compose (`core-api` ×2, `core-worker`, двухуровневый Collector), бэкап/восстановление (R-09),
readyz-диагностика (S-08), notification (опционально), `e2e/access` по матрице (IM-04), `e2e/scale` (D-28),
нагрузочные замеры P-01…P-10 (протокол).

## Трассировка в core (сквозная, начиная с этапа 1)

| Этап | Что добавляется | Критерий |
| --- | --- | --- |
| 1.1, 1.4–1.6 | `platform/tracing` (SDK, OTLP, otelslog), otelhttp + otelgrpc, `traceattrs` и реестр `(idf.observability.v1.trace)`, otelpgx, outbox/Kafka-заголовки и правило продолжения | Тесты [tracing.md](../04-infrastructure/tracing.md) §12 |
| 4, 6 | Спаны моста ML, `tms.submit`/`tms.lookup`, корни повторов и сверки с link на `trace_parent` | `decision/trace_test`; в e2e/tms тайм-аут ТМС даёт ERROR-спан |
| 8 | Спан `advisory.rag.answer`, проверка отсутствия текстов LLM в атрибутах | `tracing/redaction_test` |
| 11 | Контур `otelcol` + ClickHouse `otel` + Grafana + Prometheus в compose; алерты | По `correlation_id` ситуации в Grafana видна цепочка e2e/tms |

## Трек Т. Модуль приоритизации телеметрии (ВКР, параллельно этапам core)

| Шаг | Содержание | Критерий |
| --- | --- | --- |
| Т0 | Контракты `idf/telemetry/v1`, модуль `core/telemetry`, генерация — ✅ | `make -C core proto-generate` |
| Т1 | `rules`: YAML ↔ RuleSet, `Compile`, классификатор, коды нарушений | Таблица кодов [rules-and-config.md](../06-telemetry-module/rules-and-config.md) §3 покрыта тестами |
| Т2 | `store`, `bucket`, `decisioncache`, `engine` | T-02…T-08, инварианты, свойство-тест |
| Т3 | Фабрика с общим engine, метрики mdatagen, журнал решений, ocb `otelcol-idf`, конфигурация H1 | T-01, T-09, `otelcol-idf validate` |
| Т4 | Консоль: SQLite, use case, gRPC + gateway, long polling; клиент управления в процессоре | T-10, тесты [control-plane.md](../06-telemetry-module/control-plane.md) §9 |
| Т5 | SPA консоли | T-11 |
| Т6 | Ground truth в core и Python, `telverify`, kustomize-стенд, прогоны С1–С4 | Протокол `run.json` на каждый прогон |

Т1–Т3 не зависят от core. Т6 требует этапов 1, 4, 6 core (трассируемые сценарии КГП).

## Трек Ф. Веб-приложение (параллельно этапам core)

Экраны делаются на MSW-моках по сгенерированным из Swagger типам и подключаются к стенду по готовности этапов core:
Ф0 каркас и CI → Ф1 вход (этап 2) → Ф2 очередь и карточка (этап 5) → Ф3 рейсы и прогноз (этапы 3–4) →
Ф4 решения и операции (этап 6) → Ф5 регламенты (этап 7) → Ф6 рекомендации (этап 8) → Ф7 аналитика (этап 10) →
Ф8 приёмка интерфейса (этап 11).
Задачи и критерии — [07-frontend/implementation-plan.md](../07-frontend/implementation-plan.md).

## Правила для агента-исполнителя

1. Берите задачу целиком в пределах одного модуля и этапа. Не трогайте чужие модули, кроме добавления метода в их
   `facade` (согласованного со спецификацией).
2. Начните с доменных тестов по таблицам переходов из спецификации модуля.
3. Если спецификация неполна — допишите её в том же PR; если решение спорное — запись в open-questions.md.
4. Не добавляйте зависимостей вне [decisions.md](../01-system/decisions.md#выбранные-библиотеки-фиксируются-в-gomod-im-09) без ADR.
