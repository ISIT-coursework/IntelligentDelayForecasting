# Единый язык (ubiquitous language)

Один термин — одно значение — одно имя в коде. Новые термины добавляются сюда до использования.

| Термин (RU) | Код (Go/proto) | Таблица PostgreSQL | Определение |
| --- | --- | --- | --- |
| Диспетчер | `Role.DISPATCHER` | `identity_users.role='dispatcher'` | Пользователь, рассматривающий ситуации своих участков и подтверждающий действия |
| Аналитик | `Role.ANALYST` | `identity_users.role='analyst'` | Пользователь, управляющий регламентами и аналитикой; не подтверждает операции |
| Интеграционный клиент | `IntegrationClient` | `identity_integration_clients` | Машинный клиент (ТМС, телематика) с API-ключом и интеграционной ролью |
| Участок | `Desk` | `identity_desks` | Область доступа к рейсам. Рейс принадлежит одному участку |
| Принципал | `authctx.Principal` | — | Аутентифицированный вызывающий: id, роль, участки |
| Сеанс | `Session` | `identity_sessions` | Открытый вход пользователя; токен хранится как SHA-256 |
| Рейс | `Trip` | `trip_trips` | Перевозка с упорядоченными посещениями; ключ во внешней системе — `external_trip_id` |
| Версия плана | `PlanVersion` | `trip_plan_versions` | Неизменяемая копия плана рейса из ТМС; номер `version` 1,2,3… внутри рейса |
| Ревизия ТМС | `external_revision` | `trip_plan_versions.external_revision` | Монотонный номер записи рейса во внешней системе |
| Посещение | `Visit` | `trip_visits` | Остановка рейса у получателя; стабильный id между версиями плана |
| Получатель | `Recipient` | `trip_recipients` | Грузополучатель / точка приёмки; `code` = customerID = receiver_id корпуса RAG |
| Плановое прибытие | `planned_arrival` | `trip_visit_plans.planned_arrival_utc` | Planned_ETA из плана. **Не прогноз** |
| Окно приёмки | `reception_window` | `trip_visit_plans.window_*` | Интервал, в который получатель принимает груз (из плана) |
| Слот | `ConfirmedSlot` | `trip_visits.slot_*` | Подтверждённый ТМС интервал приёмки. Появляется только из подтверждения ТМС (IF-07) |
| Предложенный интервал | `RescheduleParameters.proposed_window` | `decision_decisions.parameters` | Интервал в запросе переноса. **Не слот** |
| Факт | `VisitFact` | `trip_visit_facts` | Отметка ТМС: прибытие, начало разгрузки, убытие, пропуск, отмена |
| Отметка телеметрии | `Position` | `trip_positions` | Координаты транспорта с временем наблюдения |
| Снимок | `TripSnapshot` | `trip_snapshots` | Неизменяемое состояние входных данных рейса на момент `as_of` |
| Актуальность | `DataFreshness` | — | `last_received_at` и признак `stale` (> 15 мин без обновления, R-07) |
| Запрос прогноза | `PredictionRequest` | `forecast_requests` | Запрос вероятности по посещению и снимку; ключ ответа — `request_id` |
| Прогноз | `Prediction` | `forecast_predictions` | Принятая (или отклонённая) вероятность задержки по посещению |
| Целевое событие | `EventDefinition` | `forecast_predictions.event_code` | Что означает вероятность: `visit_arrival_after_planned_eta` |
| Порог риска | `risk_threshold` | конфигурация | Граница сигнала (по умолчанию 0,53, включительно). Подсказка, не нарушение |
| Признаки | `VisitFeatures` | `forecast_requests.features` | Вход модели; версия преобразования — `feature_set_version` |
| Общая оценка рейса | `TripAssessment` | вычисляется | Оценка по рейсу выбранным методом или явный статус отсутствия метода (FR-04) |
| Ситуация | `Situation` | `monitoring_situations` | Единица работы диспетчера по одному посещению; сквозной `correlation_id` (S-03) |
| Причина приоритета | `PriorityReason` | `monitoring_situations.reasons` | Сработавшее правило с весом |
| Регламент | `Document` | `regulation_documents` | Логический документ получателя |
| Версия регламента | `DocumentVersion` | `regulation_versions` | Конкретный файл с периодом действия и статусом жизненного цикла |
| Разрешённые версии | `AllowedVersions` | вычисляется | PUBLISHED-версии получателя, действующие на дату (IM-06) |
| Задание индексации | `IndexJob` | `regulation_index_jobs` | Запрос сервису индексации на обработку версии |
| Проблема регламентов | `RegulationIssue` | `regulation_issues` | Конфликт положений или отсутствие регламента — задача аналитику |
| Рекомендация | `Recommendation` | `advisory_recommendations` | Ответ RAG по ситуации с проверенными ссылками |
| Ссылка (основание) | `Citation` | `advisory_citations` | Фрагмент версии регламента, сохранённый на момент ответа |
| Решение | `Decision` | `decision_decisions` | Неизменяемая фиксация выбора диспетчера (FR-09) |
| Ключ идемпотентности | `idempotency_key` | `decision_decisions.idempotency_key` | UUID команды от клиента; повтор с тем же ключом не создаёт второго решения |
| Операция ТМС | `TmsOperation` | `decision_operations` | Внешний изменяющий запрос и его жизненный цикл (FR-12) |
| Request ID | `request_id` | `decision_operations.request_id` | Локальный UUID запроса, передаваемый ТМС для сопоставления (IF-05) |
| Неизвестный исход | `OperationState.UNKNOWN` | — | После отправки нет достоверного ответа. Повтор запрещён до сверки |
| Сверка | `Reconcile` | — | Запрос статуса операции в ТМС по `request_id` без повторной отправки |
| Аудит | `AuditEntry` | `audit_entries` | Неизменяемая запись о значимом действии |
| Outbox | `outbox` | `outbox_messages` | Исходящие события, записанные в транзакции изменения |
| Inbox | `inbox` | `inbox_messages` | Обработанные входящие события (дедупликация по `event_id`) |
| Аналитическая копия | — | ClickHouse `idf_*` | Реплика выбранных таблиц через PeerDB; имеет задержку |
| Трассировка | trace | ClickHouse `otel.otel_traces` | Связанные спаны одного запроса с общим `trace_id`; ≤ 20 с (D-23) |
| Спан | span | `otel.otel_traces` | Запись об одной операции: начало, конец, атрибуты, статус |
| Ссылка трассировки | span link | — | Связь нового корня с исходной трассировкой при асинхронном продолжении |
| Класс приоритета телеметрии | `PriorityClass` P0–P3 | — | Ошибка / медленно / критично / обычное — порядок сохранения в Collector |
| Набор правил телеметрии | `RuleSet` | консоль: `ruleset_versions` | Версионируемые правила процессора `priority` |

## Запрещённые синонимы

| Не использовать | Использовать |
| --- | --- |
| ETA (для вероятности), «время опоздания» | `delay_probability`, «вероятность задержки» |
| «Подтверждённый перенос» при `ACCEPTED` | «Технический приём»; подтверждение — только `CONFIRMED` |
| shipment, order (для рейса) | `trip` |
| stop, point (для посещения) | `visit` |
| customer (для получателя) | `recipient`. `customer_name` — только поле датасета (заказчик перевозки) |
| alert, incident (для ситуации) | `situation` |
