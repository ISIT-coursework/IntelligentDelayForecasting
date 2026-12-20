# Модуль trip

**Назначение:** приём и хранение рейсов, версий плана, посещений, фактов, телеметрии; снимки;
актуальность данных. **Контракты:** `idf/trip/v1` (чтение), `idf/integration/v1` (приём).
**Требования:** FR-01, FR-02, R-04, R-07, P-08, IF-02, IF-03, IF-06, IM-05.

## Модель

### Агрегат `Trip`

| Поле | Тип | Правило |
| --- | --- | --- |
| id | xid.ID | |
| external_trip_id | string | Уникален глобально (одна ТМС) |
| desk_id | xid.ID | По `desk_code` плана; неизвестный код → элемент `INVALID/unknown_desk` |
| status | TripStatus | Из плана ТМС; `COMPLETED` также выставляется, когда все посещения терминальны |
| header | customer_name, supplier_name, gps_provider, origin(Location), distance_km, trip_start(SourceTime) | Из последней версии плана |
| current_plan_version | int64 | = max(version) |
| last_external_revision | int64 | Ревизия, принятая последней |
| last_received_at | timestamptz | max(received_at) плана, фактов, телеметрии — для актуальности |
| last_snapshot_at | timestamptz | Для политики снимков |
| version (optimistic) | int64 | Инкремент при каждом изменении агрегата |

### `PlanVersion` (неизменяема)
`trip_id, version, external_revision, source, source_event_id, received_at, content_sha256, header (jsonb), visits[]`.

`content_sha256` — SHA-256 канонического JSON плана: поля в фиксированном порядке, посещения отсортированы по
`sequence`, время — в UTC RFC 3339, без `event_id`.

### `Visit` и `VisitPlan`
- `trip_visits` — идентичность посещения: `(trip_id, external_visit_id)` уникально → стабильный `id` между версиями.
  Текущее состояние: `status`, `sequence` (из текущей версии), слот (`slot_*`), `recipient_id`.
- `trip_visit_plans` — плановые атрибуты посещения **в конкретной версии плана**:
  `(trip_id, plan_version, visit_id)` → sequence, recipient_id, location, planned_arrival(utc, tz, raw), window.
  Посещение, отсутствующее в новой версии, получает `status = CANCELLED` (reason `removed_from_plan`).

### `Recipient`
`id, code (уник.), name, reception_point_code`. Создаётся/обновляется из планов (upsert по `code`;
непустое name/reception_point_code перезаписывает пустое, иначе — последнее значение плана).

### `VisitFact`
`id, visit_id, type, occurred_at(utc,tz,raw), received_at, source_event_id`. Переходы статуса посещения:

| Факт | Из статусов | В статус |
| --- | --- | --- |
| ARRIVED | PENDING | ARRIVED |
| UNLOADING_STARTED | PENDING, ARRIVED | ARRIVED |
| DEPARTED | PENDING, ARRIVED | COMPLETED |
| SKIPPED | PENDING | SKIPPED |
| CANCELLED | PENDING, ARRIVED | CANCELLED |

Факт для посещения в терминальном статусе сохраняется (история), но статус не меняет; outcome `UPDATED`
с предупреждением в логе. Первый факт ARRIVED/DEPARTED переводит рейс `PLANNED → IN_PROGRESS`.

### `Position`
`trip_id, observed_at(utc,tz=""), received_at, lat, lon, provider, source_event_id`. Уникально
`(trip_id, observed_at)` — повтор отметки с тем же временем = `DUPLICATE`.
Хранение — `trip.positions_retention`.

### `TripSnapshot` (неизменяем)
`id, trip_id, plan_version, as_of, reason, position (последняя с observed_at ≤ as_of), visits (статусы и факты на
as_of), content_sha256, created_at`. Содержимое хранится в `jsonb` целиком — снимок самодостаточен (FR-13).

## Приём плана `IngestTripPlans`

Для каждого элемента — отдельная транзакция:

1. `INSERT trip_inbound_events(source='tms', event_id, payload_sha256) ON CONFLICT DO NOTHING`.
   Конфликт → вернуть сохранённые `result/object_id` → `DUPLICATE`.
2. Разбор и проверка элемента (сверх PGV): время со смещением; `sequence` уникальны и образуют 1..N без пропусков
   (`duplicate_visit_sequence`, `sequence_gap`); `external_visit_id` уникальны (`duplicate_external_visit_id`);
   `desk_code` существует (`unknown_desk`). Ошибка → `INVALID` (запись в inbound_events с result=INVALID).
3. `SELECT … FROM trip_trips WHERE external_trip_id = $1 FOR UPDATE`.
   - Нет рейса → создать Trip, версию 1, посещения, получателей → `CREATED`.
   - `revision < last_external_revision` → `STALE`, ничего не менять.
   - `revision == last_external_revision`: `content_sha256` равен → `DUPLICATE`; иначе → `INVALID/revision_content_mismatch`.
   - `revision > last_external_revision`: `content_sha256` равен последней версии → обновить только
     `last_external_revision`, `last_received_at` → `UPDATED` (новой версии нет); иначе создать версию N+1 → `UPDATED`.
4. При новой версии: вычислить added/removed/changed visits; outbox `TripPlanAccepted`; создать снимок
   (`PLAN_CHANGED`) и outbox `TripSnapshotCreated`, если рейс не `COMPLETED/CANCELLED`.
5. Аудит `trip.plan_accepted` (actor = интеграционный клиент).

Производительность (P-08: 1000 рейсов ≤ 120 с): элементы обрабатываются пулом из 8 горутин
(разные `external_trip_id`; одинаковые — последовательно в порядке пакета). Вставки посещений — `COPY`/batch.

## Приём фактов `IngestVisitEvents`

Для элемента: дедупликация как выше → найти рейс/посещение по внешним ID (`UNMATCHED/unknown_trip|unknown_visit`)
→ `FOR UPDATE` рейса → добавить факт, применить переход → outbox `VisitFactRecorded` → снимок `VISIT_FACT` →
`TripSnapshotCreated`. Если все посещения терминальны → рейс `COMPLETED`.

## Приём телеметрии `IngestPositions`

Пакет до 5000. Группировка по `external_trip_id`; неизвестный рейс → `UNMATCHED`. Вставка
`ON CONFLICT (trip_id, observed_at) DO NOTHING` (дубликат = `DUPLICATE`). Отметка с
`observed_at < trip_start` → `INVALID/position_before_trip_start`. Обновить `last_received_at`.
Для каждого рейса, где получена отметка новее последней и `now − last_snapshot_at ≥ position_min_interval` и
рейс `IN_PROGRESS|PLANNED` — снимок `POSITION_UPDATED` (не более одного на рейс за пакет).
В ответ — только не-`CREATED` элементы.

## Обновление слота (consumer `core.trip.decision-events`)

`TmsOperationStateChanged` с `to = CONFIRMED`, `kind = RECEPTION_RESCHEDULE` и `confirmed_slot_id` →
установить `trip_visits.slot_status=CONFIRMED, slot_external_id, slot_start/end, slot_confirmed_at, slot_operation_id`.
Без slot — проигнорировать с `Warn` (IF-07: нет связанного подтверждения — нет слота).
Слот из плана ТМС (`TmsVisit.slot`) также устанавливает `CONFIRMED` (operation_id пуст).

## Снимки

Создаются use case `CreateSnapshot(tripID, reason)` (внутренний и через фасад):

- В транзакции `FOR UPDATE` рейса; `as_of = now`; собрать данные; `content_sha256`;
  если хэш совпадает с последним снимком рейса и reason ≠ MANUAL → не создавать (вернуть последний).
- MANUAL: если последний MANUAL моложе `manual_cooldown` → вернуть его, `created=false`.
- Outbox `TripSnapshotCreated{pending_visit_ids}`.

Фоновая задача `snapshot_scheduler` (каждую минуту): рейсы `IN_PROGRESS` с
`now − last_snapshot_at ≥ scheduled_interval` → снимок `SCHEDULED` (пакетами по 100).

## Актуальность (R-07)

`freshness.last_received_at = trip.last_received_at`, `stale = now − last_received_at > trip.freshness_stale_after`.
Вычисляется при чтении (не хранится). Фасад `ListStaleActiveTrips` нужен monitoring для причины `stale_data`.

## Чтение

- Доступ: `Principal.CanAccessDesk(trip.desk_id)`, иначе `trip_not_found`. `ListTrips` для диспетчера
  принудительно фильтрует `desk_id IN principal.DeskIDs`; явный `desk_id` вне списка → `desk_not_accessible`.
- В ответах `Trip.visit_count` содержит число посещений текущей версии плана, включая список рейсов.
- `GetTrip` — Trip + посещения текущей версии (join `trip_visits` и `trip_visit_plans` текущей версии) + последняя Position.
- `GetSnapshot` — доступ через рейс снимка.

## Тесты (обязательные)

Повтор `event_id` → `DUPLICATE` без изменений; та же ревизия с другим содержимым → `INVALID`; старая ревизия → `STALE`;
посещение исчезло из плана → `CANCELLED`; два посещения одного адреса — два id (FR-02); время без смещения → `INVALID`;
факт переводит статусы по таблице; снимок не дублируется при неизменных данных; слот только из CONFIRMED с slot.
