# Консоль правил телеметрии (`telemetry-console`)

Сервис управления правилами процессора `priority` и веб-интерфейс настройки (ФТ-10, ФТ-11, НИР 4.6).
Контракты: [console_service.proto](../../../contracts/proto/idf/telemetry/v1/console_service.proto),
[collector_service.proto](../../../contracts/proto/idf/telemetry/v1/collector_service.proto).

## 1. Почему отдельный сервис

- Управление телеметрией должно работать, когда наблюдаемое приложение (core) недоступно.
- Модуль — самостоятельный результат ВКР и применяется к любому приложению.
- Поэтому консоль не использует identity, БД и код core. Общий у них только подход: contract-first, gRPC +
  grpc-gateway, интерсепторы, модель ошибок.

## 2. Устройство

| Параметр | Значение |
| --- | --- |
| Бинарь | `telemetry-console` (`core/telemetry/console/cmd/telemetry-console`) |
| Порты | HTTP `:9180` (gateway + SPA + `/healthz`), gRPC `:9190` (оператор и Collector), метрики `:9191` |
| Хранилище | SQLite (`modernc.org/sqlite`, без cgo), файл на томе `/var/lib/telemetry-console/console.db`, WAL |
| Миграции | goose, встроены |
| Prometheus | HTTP API `query_range` (`console.prometheus.base_url`) |
| Слои | `domain` (RuleSetVersion, переходы статуса) ← `app` (use case) ← `adapters/{sqlite,prometheus}`, `transport/grpc` |
| Интерсепторы | recovery → request id → logging → metrics → auth (токен → роль) → access `(idf.telemetry.v1.access)` → validation (PGV) → errors |
| Экземпляров | 1 (SQLite); перезапуск не влияет на Collector (§3.6) |

Конфигурация (YAML + env `TELCON_*`):

```yaml
http: {addr: ":9180"}
grpc: {addr: ":9190"}
metrics: {addr: ":9191"}
storage: {path: /var/lib/telemetry-console/console.db}
prometheus: {base_url: "http://prometheus:9090", timeout: 5s}
auth:                       # 🔒 только env; хранится SHA-256, сравнение константного времени
  operator_tokens: []       # TELCON_AUTH__OPERATOR_TOKENS (через запятую)
  viewer_tokens: []
  collector_tokens: []
long_poll_max_wait: 30s
instance_stale_after: 45s   # 3 × report_interval
seed_rule_set_file: /etc/telemetry-console/ruleset.idf.yaml   # первая ACTIVE-версия при пустой БД
```

## 3. Сценарии (use case)

### 3.1 CreateRuleSetDraft / UpdateRuleSetDraft

Сохранить черновик (`DRAFT`, `version = max + 1`), вернуть результат `rules.Compile` информативно.
Обновление — только `DRAFT` (иначе `version_not_draft`), с оптимистической блокировкой по `updated_at`.

### 3.2 ValidateRuleSet

`rules.Compile` без записи. Ответ 200 с `valid` и нарушениями.

### 3.3 PublishRuleSetVersion

В одной транзакции SQLite (`BEGIN IMMEDIATE`):

1. Версия существует и `DRAFT` — иначе `ruleset_version_not_found` / `version_not_draft`.
2. Текущая активная = `expected_active_version` — иначе `active_version_changed` (409, `details` содержит текущую).
3. `rules.Compile` — нарушения → `ruleset_invalid` (400) со списком.
4. Прежняя ACTIVE → SUPERSEDED; версия → ACTIVE, `checksum = sha256(Canonical)`, `published_by/at`.
5. Запись в `audit_events`.

После фиксации — сигнал всем ожидающим long-poll (§3.5).

### 3.4 RestoreRuleSetVersion

Источник `SUPERSEDED` → новая версия (копия `rule_set`, `based_on_version = source`) проходит те же шаги
3–5 атомарно. История линейна; восстановленная версия получает новый номер (откат виден в истории).

### 3.5 GetActiveRuleSet (Collector, long polling)

```
active := repo.Active()
if active.version == known_version && active.checksum == known_checksum:
    wait min(req.wait, long_poll_max_wait) на канал публикации или ctx.Done()
    после ожидания перечитать; не изменилось -> not_modified
return active
```

Канал публикации — `sync.Cond`/broadcast-канал в памяти процесса. Ответ без изменений не пишет в БД.

### 3.6 ReportInstanceStatus

Upsert `collector_instances` по `instance_id`; если изменилась `applied_version` или пришла `apply_error` —
строка в `instance_events` (отметки смены версии на графиках). Перезапуск консоли: экземпляры продолжают
работу на своих версиях и переподключаются; список восстанавливается из БД, `stale` — по `last_seen_at`.

### 3.7 DiffRuleSetVersions

Обе версии → `Canonical` JSON → обход дерева; массивы правил сопоставляются по `name`, бюджеты — по `class`.
Результат — список `FieldChange{field, base_value, target_value}` в порядке путей.

### 3.8 GetProcessorOverview

Набор PromQL из §5 через `query_range` (`range`, `step`), параллельно, тайм-аут 5 с; маркеры смены версий —
из `instance_events`. Недоступность Prometheus — `dependency_unavailable` (503), остальные экраны работают.

## 4. Веб-интерфейс

SPA (React + TypeScript), раздаётся консолью с `/telemetry/` (через proxy, D-25). Клиент API генерируется из
`telemetry.swagger.json`. Роль определяется токеном; VIEWER не видит кнопок изменения.

| Экран | Содержание | Действия |
| --- | --- | --- |
| Правила (редактор) | Раздельные вкладки «Трассировки» и «Журналы»; для трассировок — статус, длительность (порог, шаблон имени, только корень), атрибут, OTTL; для журналов — уровень, атрибут, OTTL. Отдельные панели «Окно», «Буфер», «Бюджеты» (P0–P3: скорость, всплеск, доля P3 с суммой против общего бюджета), «Самостоятельные журналы», «Режим сбоя» | Сохранить черновик, Проверить (нарушения подсвечивают поля по `field`), Опубликовать |
| Публикация | Диалог с diff относительно активной версии и полем комментария; `expected_active_version` берётся из загруженной активной | Подтвердить; при 409 — перечитать и показать новый diff |
| История | Таблица версий: номер, статус, автор, время, комментарий, контрольная сумма | Сравнить две версии, Вернуть (Restore) с обязательным комментарием |
| Экземпляры | `instance_id`, сборка, применённая версия и время перехода, отклонённая версия и ошибка, режим, заполнение буфера, признак `stale` | — |
| Панель контроля | Графики §5 с отметками смены версий | Интервал 15 мин … 7 дней |

Требования интерфейса (НИР 4.6): активная версия и время перехода каждого экземпляра видны на главной;
конфликт бюджетов показывает конкретные значения и не меняет активную версию; рядом отображаются
заполнение буфера и очереди экспортёра, отказы, вытеснения, CPU и RSS.

## 5. Панель контроля

Префикс метрик процессора — `otelcol_processor_priority_` (опущен ниже как `p_`).

| Ряд (`Series.name`) | PromQL |
| --- | --- |
| `buffer_fill_ratio` | `p_buffer_used_bytes / p_buffer_capacity_bytes` |
| `exporter_queue_fill_ratio` | `otelcol_exporter_queue_size / otelcol_exporter_queue_capacity` |
| `groups_received_rate` | `sum by (class) (rate(p_groups_admitted_total[1m]) + rate(p_groups_rejected_total[1m]))` |
| `groups_exported_rate` | `sum by (class) (rate(p_groups_exported_total[1m]))` |
| `groups_evicted_rate` | `sum by (class) (rate(p_groups_evicted_total[1m]))` |
| `groups_rejected_rate` | `sum by (class, reason) (rate(p_groups_rejected_total[1m]))` |
| `groups_dropped_rate` | `sum by (class, reason) (rate(p_groups_dropped_total[1m]))` |
| `late_items_rate` | `sum by (outcome) (rate(p_late_items_total[1m]))` |
| `receiver_refused_rate` | `sum(rate(otelcol_receiver_refused_spans_total[1m])) + sum(rate(otelcol_receiver_refused_log_records_total[1m]))` |
| `cpu_cores` | `rate(otelcol_process_cpu_seconds_total[1m])` |
| `rss_bytes` | `otelcol_process_memory_rss_bytes` |

Фильтр `instance_id` → метка `service_instance_id`. Имена метрик сверяются с версией сборки (формат экспорта
внутренней телеметрии может добавлять суффиксы `_total`, `_bytes`).

## 6. Хранилище (SQLite)

```sql
CREATE TABLE ruleset_versions (
  version          INTEGER PRIMARY KEY,
  status           TEXT NOT NULL CHECK (status IN ('draft','active','superseded')),
  rule_set_json    TEXT NOT NULL,            -- protojson RuleSet
  comment          TEXT NOT NULL DEFAULT '',
  based_on_version INTEGER NOT NULL DEFAULT 0,
  checksum         TEXT NOT NULL DEFAULT '', -- заполняется при публикации
  created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
  published_by TEXT, published_at TEXT
);
CREATE UNIQUE INDEX ruleset_one_active ON ruleset_versions(status) WHERE status = 'active';

CREATE TABLE collector_instances (
  instance_id TEXT PRIMARY KEY, build_version TEXT NOT NULL DEFAULT '',
  applied_version INTEGER NOT NULL DEFAULT 0, applied_checksum TEXT NOT NULL DEFAULT '', applied_at TEXT,
  rejected_version INTEGER NOT NULL DEFAULT 0, apply_error TEXT NOT NULL DEFAULT '',
  mode TEXT NOT NULL DEFAULT 'normal', buffer_used_bytes INTEGER NOT NULL DEFAULT 0,
  buffer_capacity_bytes INTEGER NOT NULL DEFAULT 0, last_seen_at TEXT NOT NULL
);

CREATE TABLE instance_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT, instance_id TEXT NOT NULL, kind TEXT NOT NULL, -- applied | rejected | mode
  version INTEGER NOT NULL DEFAULT 0, detail TEXT NOT NULL DEFAULT '', at TEXT NOT NULL
);
CREATE INDEX instance_events_at ON instance_events(at);

CREATE TABLE audit_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT, actor TEXT NOT NULL, action TEXT NOT NULL, -- create|update|publish|restore
  version INTEGER NOT NULL, detail TEXT NOT NULL DEFAULT '', at TEXT NOT NULL
);
```

`actor` — имя токена из конфигурации (`operator:alice`), сам токен не хранится. `instance_events` старше 30 дней удаляются.

## 7. Ошибки

| Код | gRPC / HTTP | Условие |
| --- | --- | --- |
| `unauthenticated` | Unauthenticated / 401 | Нет или неизвестный токен |
| `permission_denied` | PermissionDenied / 403 | Роль не входит в правило метода |
| `invalid_argument` | InvalidArgument / 400 | Нарушение PGV запроса |
| `ruleset_invalid` | InvalidArgument / 400 | `rules.Compile` вернул нарушения (`violations`) |
| `ruleset_version_not_found` | NotFound / 404 | |
| `version_not_draft` | FailedPrecondition / 409 | Изменение или публикация не черновика |
| `version_not_superseded` | FailedPrecondition / 409 | Restore не из SUPERSEDED |
| `active_version_changed` | Aborted / 409 | `expected_active_version` устарела |
| `dependency_unavailable` | Unavailable / 503 | Prometheus недоступен (только панель) |
| `internal` | Internal / 500 | Прочее |

## 8. Безопасность

- Консоль и Grafana доступны только через proxy и только из `ops_allowed_cidrs` (NET-23); gRPC 9190 — внутренняя сеть.
- Токены — только env; в логах и аудите — имя токена.
- OTTL из правил исполняется только процессором над данными телеметрии; консоль лишь компилирует выражения.
  Лимиты длины выражений и числа правил — в proto.
- SPA: CSP `default-src 'self'`, без внешних скриптов.

## 9. Тесты

| Тест | Проверка |
| --- | --- |
| `app/publish_test` | Черновик → ACTIVE, прежняя → SUPERSEDED, единственность ACTIVE (индекс), 409 при устаревшей `expected_active_version`, 400 со списком нарушений |
| `app/restore_test` | Новая версия-копия, линейная история |
| `app/longpoll_test` | Ожидание до публикации; `not_modified` по тайм-ауту; отмена ctx |
| `app/diff_test` | Сопоставление правил по имени и бюджетов по классу |
| `transport/access_test` | Каждый RPC имеет правило; VIEWER не публикует; COLLECTOR не читает историю |
| `adapters/prometheus_test` | Запросы §5 против записанных ответов `query_range` |
| e2e `console_collector_test` | Сборка процессора + консоль: публикация → применение экземпляром ≤ `poll_wait` → отчёт → отметка в `instance_events` |
