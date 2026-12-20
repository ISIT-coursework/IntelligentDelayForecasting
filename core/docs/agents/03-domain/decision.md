# Модуль decision

**Назначение:** фиксация решений диспетчера, операции ТМС (создание, отправка, приём статусов, сверка),
трассировка оснований. **Контракты:** `idf/decision/v1`, `TmsIntegrationService.PublishOperationUpdates`,
[`tms-outbound.openapi.yaml`](../../../contracts/external/tms-outbound.openapi.yaml).
**Требования:** FR-09–FR-13, R-01, R-02, R-03, R-04, R-08, IF-04, IF-05, IF-07, P-05, P-06, U-05, U-07.

## Модель

### Агрегат `Decision` (неизменяем)

Поля — proto `Decision` + `payload_sha256` (SHA-256 канонического содержимого команды: situation_id,
plan_version, kind, recommendation_id, outcome, parameters, rationale, basis_citation_ids). Уникальность:
`UNIQUE (decided_by, idempotency_key)`.

### Агрегат `TmsOperation`

Поля — proto `TmsOperation` + `request_payload` (jsonb — тело, отправляемое в ТМС, фиксируется при создании и
**не меняется** между попытками), `base_revision` (для PLAN_CHANGE), `version` (optimistic).
`request_id` и `external_idempotency_key` — UUIDv7, создаются один раз.

### Машина состояний операции (НОРМАТИВНО)

| Из | Событие | В | Источник |
| --- | --- | --- | --- |
| PREPARED | `BeginSend` (attempts < max) | SENDING | SYSTEM |
| PREPARED | `GiveUp` (attempts ≥ `max_submit_attempts`) | FAILED | SYSTEM |
| SENDING | ответ: Accepted | ACCEPTED | SUBMIT_RESPONSE |
| SENDING | ответ: InProgress | PENDING | SUBMIT_RESPONSE |
| SENDING | ответ: Confirmed (+slot для переноса) | CONFIRMED | SUBMIT_RESPONSE |
| SENDING | ответ: Rejected | REJECTED | SUBMIT_RESPONSE |
| SENDING | NotDelivered | PREPARED (next_attempt_at = backoff) | SUBMIT_RESPONSE |
| SENDING | Unknown (тайм-аут, обрыв, 5xx≠503, мусор) | UNKNOWN | SUBMIT_RESPONSE |
| SENDING | истекла аренда (`sending_deadline < now`): рестарт или зависание экземпляра | UNKNOWN (`sending_lease_expired`) | SYSTEM |
| ACCEPTED | callback/сверка: in_progress | PENDING | TMS_CALLBACK / RECONCILIATION |
| ACCEPTED, PENDING | callback/сверка: confirmed | CONFIRMED | TMS_CALLBACK / RECONCILIATION |
| ACCEPTED, PENDING | callback/сверка: rejected | REJECTED | TMS_CALLBACK / RECONCILIATION |
| UNKNOWN | сверка: найдено, статус X | состояние по X (ACCEPTED/PENDING/CONFIRMED/REJECTED) | RECONCILIATION |
| UNKNOWN | сверка: 404 (не найдено) | PREPARED (можно отправлять снова) | RECONCILIATION |
| UNKNOWN | callback со статусом X | состояние по X | TMS_CALLBACK |
| PREPARED | callback со статусом X (ACCEPTED/PENDING/CONFIRMED/REJECTED) | состояние по X: ТМС получила запрос, сверка не нашла его из-за гонки | TMS_CALLBACK |
| UNKNOWN | `reconcile_attempts ≥ reconcile_max_attempts` | UNKNOWN (остаётся; `next_attempt_at` = null, требуется ручная сверка) | SYSTEM |
| CONFIRMED, REJECTED, FAILED | любое | без изменений (идемпотентно; расхождение → лог `Error`, метрика) | — |
| PENDING | callback: accepted | без изменений (регресс статуса игнорируется) | — |

Правила:
- **Изменяющий запрос отправляется ТОЛЬКО из PREPARED** (R-02, R-03). Из UNKNOWN — только после 404 сверки.
- `confirmed` для RECEPTION_RESCHEDULE без slot → состояние UNKNOWN (`confirmation_without_slot`) и сверка (IF-07).
- Каждый переход: запись `decision_operation_transitions`, outbox `TmsOperationStateChanged`, аудит.

## RecordDecision (P-05 ≤ 2 с)

Вход — `RecordDecisionRequest`. Шаги:

1. **Межполевые проверки** (`validation_failed`/коды):
   kind=NO_ACTION ⇒ parameters пусто; PLAN_CHANGE ⇒ `plan_change`; RECEPTION_RESCHEDULE ⇒ `reschedule`
   (`decision_parameters_mismatch`). `recommendation_id` задан ⇔ outcome ∈ {ACCEPTED, MODIFIED, REJECTED};
   не задан ⇒ outcome ∈ {UNSPECIFIED, NONE} (нормализуется в NONE). Окно переноса: `start < end`, `start > now`
   (`reschedule_window_invalid`).
2. **Идемпотентность (быстрый путь):** найти решение по `(principal.ID, idempotency_key)`.
   Найдено: `payload_sha256` совпал → вернуть решение и операцию, `replayed = true` (HTTP 200), без отправки;
   не совпал → `idempotency_key_reused`.
3. Ситуация (`monitoring/facade`) → нет/чужой участок → `situation_not_found`; CLOSED → `situation_closed`.
4. Рекомендация (если задана) → `advisory/facade` → нет → `recommendation_not_found`; другая ситуация →
   `recommendation_situation_mismatch`. `basis_citation_ids` ⊆ citation_id рекомендации, иначе `validation_failed`.
5. Контекст посещения (`trip/facade.GetVisitContext`): `plan_version ≠ current_plan_version` →
   `plan_version_conflict` (metadata.current_plan_version). Посещение терминально / рейс завершён →
   `visit_not_actionable`. PLAN_CHANGE: все visit_id из рейса, `new_sequence ≤ N`, без повторов
   (`plan_change_invalid`). RECEPTION_RESCHEDULE: у получателя есть `reception_point_code`, иначе
   `reschedule_insufficient_data{missing_fields: ["recipient.reception_point_code"]}` (FR-11).
6. **Транзакция:**
   - повторная проверка идемпотентности (`INSERT … ON CONFLICT (decided_by, idempotency_key) DO NOTHING`;
     конфликт → шаг 2);
   - нет нетерминальной операции того же вида по посещению (`operation_in_progress`) — проверка с блокировкой
     `SELECT … FOR UPDATE` по `visit_id`;
   - вставить Decision; для kind ≠ NO_ACTION — TmsOperation(PREPARED, request_payload, base_revision =
     `external_revision` текущей версии плана, `next_attempt_at = now`);
   - outbox `DecisionRecorded`; аудит `decision.recorded` (+ `tms_operation.created`).
7. **После коммита** — одна синхронная попытка отправки `Dispatch(operation_id)` с тайм-аутом
   `submit_inline_timeout` (ошибка не влияет на ответ: операция уже зафиксирована; при неудаче её подхватит
   `tms_dispatcher`).
8. Ответ: решение + текущее состояние операции, HTTP 201.

**Проверка версии плана и полномочий выполняется до отправки** (FR-10). Решение сохраняется при любом исходе
отправки (R-02).

## Dispatch(operationID) — отправка

Используется inline и фоновым `tms_dispatcher`.

1. Транзакция A: `SELECT … FOR UPDATE SKIP LOCKED`; не PREPARED → выход. attempts ≥ max → FAILED (`delivery_failed`).
   Иначе → SENDING, `submit_attempts += 1`, `sending_owner = instance_id`,
   `sending_deadline = now + tms.request_timeout + tms.sending_lease_margin`, transition, outbox. Коммит.
   Тайм-аут сетевого вызова (≤ `request_timeout`, inline — ≤ `submit_inline_timeout`) всегда меньше аренды,
   поэтому живой экземпляр успевает записать исход до её истечения.
2. Сетевой вызов `TmsGateway.Submit*` с `request_payload`, `Idempotency-Key`, `request_id` (вне транзакции).
3. Транзакция B: `FOR UPDATE`; если состояние уже не SENDING (пришёл callback быстрее ответа) — применить
   правило «регресс игнорируется»; иначе переход по `SubmitOutcome` (таблица выше и маппинг в
   [external-integrations.md](../02-contracts/external-integrations.md#тмс-исходящие-операции-decision-adapterstms)).
   UNKNOWN → `next_attempt_at = now + reconcile_backoff[0]`.

## Reconcile(operationID) — сверка

Фоновая `tms_reconciler` и RPC `ReconcileOperation` (RPC: только UNKNOWN/ACCEPTED/PENDING, иначе
`operation_not_reconcilable`; ТМС недоступна → `dependency_unavailable`).

1. `TmsGateway.LookupByRequest(request_id)`.
2. Транзакция: `FOR UPDATE`; `reconcile_attempts += 1`; применить переход (таблица); если состояние не
   изменилось — `next_attempt_at = now + reconcile_backoff[min(i, len-1)]`.
3. **Изменяющий запрос при сверке не отправляется никогда.** Переход UNKNOWN → PREPARED делает операцию
   доступной `tms_dispatcher` для штатной отправки с тем же `request_id` и ключом.

Расписание: UNKNOWN — по `reconcile_backoff`; ACCEPTED/PENDING — каждые `pending_reconcile_interval`
(на случай потерянного callback, P-06 ≤ 30 с при доступном обмене обеспечивается callback-ом).

## Приём обратных статусов `ApplyOperationUpdates`

Для каждого элемента — транзакция:
1. Дедупликация `decision_inbound_updates(source='tms', event_id)` → `DUPLICATE` (R-04).
2. Операция по `request_id` → нет → `UNMATCHED` + лог `Warn` + метрика (IF-05: ошибка сопоставления регистрируется).
3. `external_operation_id` пустой у операции → сохранить; отличается от сохранённого → `INVALID/external_operation_id_mismatch`.
4. Переход по таблице (source = TMS_CALLBACK). `confirmed` переноса без slot → `INVALID/slot_required`
   (состояние не меняется; IF-07).
5. Outcome `UPDATED` (или `DUPLICATE`, если переход не изменил состояние).

## Восстановление после рестарта (R-08)

`ExpireSendingLeases` — шаг каждой итерации `tms_reconciler`: операции `SENDING` с `sending_deadline < now`
(`FOR UPDATE SKIP LOCKED`) → `UNKNOWN` (reason `sending_lease_expired`, `next_attempt_at = now`) — затем
обычная сверка. Это работает при любом числе экземпляров: рестарт одного не трогает отправки, которые
сейчас выполняют другие. После рестарта операция попадает в сверку не позже чем через
`request_timeout + sending_lease_margin + 5 с` (≈ 20 с). Операции `PREPARED`, `ACCEPTED`, `PENDING`, `UNKNOWN`
подхватываются воркерами по `next_attempt_at` — данные в PostgreSQL, ничего не теряется.

Если ответ ТМС пришёл, а состояние уже не SENDING (аренда истекла из-за паузы процесса), Транзакция B применяет
правило «регресс игнорируется» и пишет `Warn` + метрику `idf_tms_late_submit_response_total`; итог
определяет сверка.

## Чтение

- Доступ: через `desk_id` ситуации/рейса; иначе `*_not_found`.
- `GetDecisionTrace` (FR-13): решение → операция с transitions → рекомендация (`advisory/facade`) с citations →
  прогноз (`forecast/facade.GetPrediction`, id из рекомендации; если рекомендации нет —
  `forecast/facade.GetCurrentPredictionAt(visit_id, decided_at)`) → снимок (`trip/facade.GetSnapshot`) → версия плана (`GetPlanVersion`) →
  аудит по объектам {decision, operation, situation} (`audit/facade.ListByObjects`).

## Тесты (обязательные)

Три повтора с одним ключом → 1 решение и 1 вызов `Submit` (R-03); ключ с другим содержимым → 409; версия плана
устарела → 409 без записи; тайм-аут отправки → UNKNOWN, `Submit` больше не вызывается до сверки (R-02);
сверка 404 → PREPARED → повторная отправка с ТЕМ ЖЕ request_id и ключом; рестарт с SENDING → UNKNOWN по истечении аренды (R-08); два экземпляра: рестарт одного не переводит в UNKNOWN
отправку, выполняемую другим;
callback до ответа на отправку; повтор callback → DUPLICATE (R-04); `confirmed` переноса без slot не подтверждает;
аналитик получает 403 на RecordDecision (FR-15); полная таблица переходов (разрешённые и запрещённые).
