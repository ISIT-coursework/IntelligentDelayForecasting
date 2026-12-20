# Трассировка требований

| Требование | Модуль / механизм | Контракт | Проверка |
| --- | --- | --- | --- |
| FR-01 Получение рейсов, без дублей | trip `IngestTripPlans`, `trip_inbound_events`, ревизии | `PublishTripPlans` | e2e/import |
| FR-02 Упорядоченные посещения | trip `trip_visits` (стабильный id), `trip_visit_plans` | `Visit.sequence` | e2e/import |
| FR-03 Вероятность по точке | forecast приём результата, признаки `visit-features/v1` | `Prediction`, события прогноза | e2e/forecast, эталон |
| FR-04 Общая оценка рейса | forecast `TripAssessment`, метод `none` | `TripAssessment` | unit forecast |
| FR-05 Приоритетный перечень | monitoring правила, `ListSituations` | `SituationService` | unit monitoring, P-01 |
| FR-06 Версии регламентов | regulation машина состояний | `RegulationService` | e2e/regulation |
| FR-07 Поиск в разрешённых версиях | regulation `ListAllowedVersions`, advisory фильтр ссылок | `AskRegulations`, `SearchRegulations` | unit advisory |
| FR-08 Рекомендация | advisory `CreateRecommendation` | `Recommendation` | контрольные 30 ситуаций |
| FR-09 Решение | decision `RecordDecision`, идемпотентность | `RecordDecision` | e2e/tms |
| FR-10 Изменение плана | decision PLAN_CHANGE, проверка версии | `PlanChangeParameters`, ТМС `/v1/plan-change-requests` | e2e/tms |
| FR-11 Перенос приёмки | decision RECEPTION_RESCHEDULE, `reschedule_insufficient_data` | `RescheduleParameters` | e2e/tms |
| FR-12 Сопровождение операции | decision машина состояний | `OperationState` | unit decision, e2e/tms |
| FR-13 История | снимки, прогнозы, citations, transitions, audit | `GetDecisionTrace` | e2e/tms |
| FR-14 Аналитика | analytics, ClickHouse, `data_as_of` | `AnalyticsService` | integration analytics |
| FR-15 Доступ на сервере | access-политика proto, `CanAccessDesk`, 404 вне области | `(idf.access.v1.access)` | e2e/access |
| R-02 Тайм-аут → UNKNOWN | decision `Dispatch` | | e2e/tms |
| R-03 Три повтора → 1 операция | `(decided_by, idempotency_key)`, `Idempotency-Key` ТМС | | e2e/tms |
| R-04 Повтор события → 1 изменение | inbound_events, inbox | `event_id` | e2e/import, e2e/tms |
| R-05 ML недоступен | forecast `UNAVAILABLE`, карточка без прогноза | `ForecastAvailability` | e2e/forecast |
| R-06 Поиск недоступен | advisory `UNAVAILABLE` | `AnswerStatus` | unit advisory |
| R-07 Устаревание 15 мин | trip `DataFreshness`, правило `stale_data` | `DataFreshness` | unit trip/monitoring |
| R-08 Рестарт → сверка | decision `ExpireSendingLeases` (аренда SENDING) | | e2e/tms |
| R-09 Восстановление | deploy backup/restore | | процедура испытания |
| R-10 Сбой новой версии | regulation (версии независимы) | | e2e/regulation |
| P-01…P-10 | индексы, тайм-ауты, пулы | | нагрузочный протокол |
| IF-01 Спецификация ТМС | `tms-outbound.openapi.yaml` + `idf/integration/v1` | | ревью |
| IF-04/05 Ключ и request_id | `decision_operations` | | e2e/tms |
| IF-06 Проверка структуры | PGV + строгий JSON | | e2e/import |
| IF-07 Слот только из подтверждения | trip consumer decision-events | | e2e/tms |
| IF-08 PDF | regulation сигнатура + indexing `no_text_layer` | | e2e/regulation |
| IF-10 Классы ошибок | `ItemError.error_class`, OpenAPI ТМС | | unit trip/decision |
| IM-03, IM-10 Секреты | env-only, маскирование | | тест журнала |
| IM-04 Проверка полномочий | интерсептор + use case | | e2e/access |
| IM-05 UTC | `SourceTime`, `timeparse` | | unit platform |
| IM-06 Только регламенты получателя | `ListAllowedVersions`, фильтр ссылок | | unit advisory |
| IM-07 RAG без прав на ТМС | depguard `advisory-no-tms` | | golangci-lint |
| IM-08 Вероятность в [0;1] | forecast приём | | unit forecast |
| S-01 Версия сборки | buildinfo | | `core version` |
| S-02 Три набора автопроверок | e2e/import, e2e/forecast, e2e/tms | | CI |
| S-03 Сквозной идентификатор | `correlation_id = situation_id` | `EventEnvelope.correlation_id` | e2e/tms (аудит по correlation) |
| S-04 Версии модели и признаков | `model_version`, `feature_set_version` | `Prediction` | unit forecast |
| S-06 Шаблон конфигурации | `config.example.yaml` | | ревью |
| S-07 Демо-набор | `core import demo` | | ручная проверка |
| S-08 Диагностика зависимостей | `/readyz` | | ручная проверка |
| U-01 Время сценария диспетчера −20 % | Основной сценарий [screens.md](../07-frontend/screens.md) §0 | | [web · 07-acceptance.md](../../../typescript/docs/07-acceptance.md) |
| U-02, U-04 Карточка за 1 действие; причина, риск, актуальность в 1 карточке | `GetSituationCard`; строка очереди — ссылка | | [web · queue.test.tsx](../../../typescript/apps/web/src/app/router/queue.test.tsx) |
| U-03 Фрагмент за ≤ 2 действия | `Citation.text` в рекомендации | | [web · Answer.test.tsx](../../../typescript/apps/web/src/widgets/recommendation-panel/ui/Answer.test.tsx) |
| U-05 Состояние текстом | `OperationState` + [ui-texts-and-states.md](../07-frontend/ui-texts-and-states.md) §1 | | [web · decision.test.tsx](../../../typescript/apps/web/src/app/router/decision.test.tsx) |
| U-06 Пояснение у поля, значения сохраняются | `ErrorResponse.details.fields` → поля формы | | [web · decision.test.tsx](../../../typescript/apps/web/src/app/router/decision.test.tsx) |
| U-07 Экран подтверждения | `features/record-decision`, шаг подтверждения | | [web · decision.test.tsx](../../../typescript/apps/web/src/app/router/decision.test.tsx) |
| U-08 Сценарий с клавиатуры | `jsx-a11y`, ссылки и кнопки, видимый фокус | | [web · flows.spec.ts](../../../typescript/apps/web/e2e/flows.spec.ts) |
| U-09 Причина отсутствия оценки | `VisitForecast.reason_*`, `TripAssessment.status`, `AnswerStatus` | | [web · queue.test.tsx](../../../typescript/apps/web/src/app/router/queue.test.tsx) |
| U-10 Фильтр по состоянию и получателю | `ListSituationsRequest` | | [web · queue.test.tsx](../../../typescript/apps/web/src/app/router/queue.test.tsx) |
| S-03 Сквозной идентификатор (трассировки) | `idf.correlation_id`, W3C Trace Context, span links (D-23) | `traceparent` в HTTP/gRPC/Kafka | tracing_test, propagation_test |
| IM-10 Секреты вне телеметрии | запрещённые атрибуты, `attributes/redact` | | tracing/redaction_test |

## Модуль приоритизации телеметрии (ВКР)

Требования ФТ-01…ФТ-11 и НФТ НИР → решения и тесты — [06-telemetry-module/README.md](../06-telemetry-module/README.md) §6.
