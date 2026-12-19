# Правила и конфигурация процессора

Модель правил — `idf.telemetry.v1.RuleSet` ([ruleset.proto](../../../contracts/proto/idf/telemetry/v1/ruleset.proto)).
Пакет `core/telemetry/rules` — единственная реализация разбора, проверки и компиляции; её используют и
процессор, и консоль, поэтому «прошло проверку в консоли» ⇔ «применится в процессоре».

## 1. Конфигурация компонента (YAML Collector)

Статическая часть — то, что не меняется без перезапуска. Правила — отдельно (§2).

```yaml
processors:
  priority:
    # Начальная версия правил: файл YAML в формате RuleSet (§4) ИЛИ inline-блок initial_rule_set.
    initial_rule_set_file: /etc/otelcol/ruleset.idf.yaml
    # initial_rule_set: {...}

    control:                         # необязательно; без блока правила только из YAML
      endpoint: telemetry-console:9190
      token: ${env:TELCON_COLLECTOR_TOKEN}
      tls: {insecure: true}          # внутренняя сеть стенда
      instance_id: ${env:HOSTNAME}   # по умолчанию service.instance.id
      poll_wait: 25s                 # long polling, ≤ 30 с
      report_interval: 15s
      cache_file: /var/lib/otelcol/ruleset.cache.json

    tick: 100ms                      # таймер окна
    export_timeout: 60s              # предел повторов передачи одной группы
    shutdown_flush_timeout: 5s
    piece_overhead_bytes: 256
    group_overhead_bytes: 512
    decision_log:
      enabled: false
      path: /var/lib/otelcol/decisions.jsonl
```

`Config.Validate()`: есть ровно один источник начальных правил; длительности > 0; `poll_wait ≤ 30s`;
начальные правила проходят `rules.Compile` — иначе Collector не стартует.

## 2. Семантика RuleSet

| Поле | Смысл | По умолчанию КГП |
| --- | --- | --- |
| `window.decision_wait` | Окно накопления группы | 30 с |
| `window.decision_cache_ttl` | Срок решения для поздних элементов; ≥ `decision_wait` | 5 мин |
| `window.decision_cache_max_entries` | Ёмкость кеша решений | 200 000 |
| `buffer.max_bytes` | Ёмкость буфера (сериализованный OTLP), на экземпляр | 64 МиБ |
| `buffer.max_group_bytes` | Предел одной группы | 1 МиБ |
| `buffer.shed_high_watermark` / `shed_low_watermark` | Гистерезис режима Shedding | 0,85 / 0,70 |
| `budget.total_bytes_per_second` | Бюджет выходного потока **на экземпляр**; общий поток = N шлюзов × значение | 32 КиБ/с |
| `budget.classes[]` | Скорость и всплеск по классу; `min_share` — гарантированная доля | см. §4 |
| `span_rules[]` | Условие по спану → класс; одно из: `status_error`, `duration`, `attribute`, `ottl` | см. §4 |
| `log_rules[]` | Условие по записи журнала → класс; одно из: `min_severity_number`, `attribute`, `ottl` | см. §4 |
| `standalone_logs` | Защита самостоятельных WARN+ | WARN, очередь в P2, ≤ 25 % бюджета P2 |
| `failure_mode` | Поведение при сбое | `PASSTHROUGH` |

Условия:

- `status_error` — `span.status.code == ERROR`.
- `duration` — `end − start ≥ threshold`; `span_name_pattern` (RE2) и `root_only` сужают спаны.
- `attribute` — поиск ключа в атрибутах записи → scope → resource; `EQUALS` сравнивает строковое представление
  (`true`, `42`, `str`); `GREATER_OR_EQUAL`/`LESS_OR_EQUAL` — числа (int/double), иначе условие ложно.
- `ottl` — выражение-условие OTTL (`ottlspan` / `ottllog`), компилируется один раз при `Compile`.
- Правила независимы; при нескольких совпадениях действует высший класс.

## 3. Проверка (`rules.Compile`)

```go
func Compile(rs *telemetryv1.RuleSet) (*Compiled, []*telemetryv1.RuleViolation)
func LoadYAML(b []byte) (*telemetryv1.RuleSet, error)        // YAML → JSON → protojson (DiscardUnknown=false)
func Canonical(rs *telemetryv1.RuleSet) []byte              // детерминированный protojson для checksum
```

Порядок: PGV `ValidateAll()` → смысловые проверки → компиляция OTTL/RE2. Возвращаются ВСЕ нарушения.

| Код | Условие |
| --- | --- |
| `required` | Нет обязательного поля (из PGV) |
| `invalid_value` | Нарушено ограничение PGV (диапазон, шаблон имени) |
| `duplicate_rule_name` | Имя правила повторяется среди `span_rules` и `log_rules` |
| `ottl_syntax` | Выражение OTTL не разбирается или не является условием |
| `ottl_context` | Путь недоступен в контексте (`ottlspan`/`ottllog`) |
| `regex_syntax` | Ошибка RE2 в `span_name_pattern` или `MATCHES` |
| `numeric_value` | Нечисловое `value` для числового оператора |
| `missing_class_budget` / `duplicate_class_budget` | Не ровно один бюджет на каждый класс P0–P3 |
| `budget_exceeds_total` | Σ `bytes_per_second` классов > `total_bytes_per_second` |
| `p0_budget_zero` | У P0 нулевая скорость или всплеск |
| `burst_below_max_group` | У класса со скоростью > 0 `burst_bytes < max_group_bytes` |
| `max_group_exceeds_buffer` | `max_group_bytes > max_bytes / 4` |
| `watermark_order` | `shed_low_watermark ≥ shed_high_watermark` |
| `cache_ttl_below_wait` | `decision_cache_ttl < decision_wait` |
| `min_share_not_allowed` | `min_share > 0` у класса, отличного от P3 |
| `min_share_too_large` | `min_share` P3 > 0,5 |
| `standalone_share` | `standalone_logs.max_share_of_class` вне (0; 1] |

`field` нарушения — путь protojson (`budget.classes[3].burst_bytes`, `span_rules[1].ottl`). Тексты сообщений —
на русском, без внутренних подробностей парсера сверх позиции ошибки.

## 4. Набор правил КГП по умолчанию

Файл `core/deploy/otelcol/ruleset.idf.yaml` (и первая версия, загружаемая в консоль при пустой БД):

```yaml
description: "КГП, стенд H1 (2 шлюза): правила по умолчанию"
window:
  decision_wait: 30s
  decision_cache_ttl: 300s
  decision_cache_max_entries: 200000
buffer:
  max_bytes: 67108864            # 64 МиБ на шлюз (контейнер 512 МиБ, memory_limiter 400 МиБ)
  max_group_bytes: 1048576       # 1 МиБ
  shed_high_watermark: 0.85
  shed_low_watermark: 0.70
budget:
  total_bytes_per_second: 32768  # 32 КиБ/с на шлюз × 2 = 64 КиБ/с: диск otel ≤ 2 ГиБ за 48 ч (telemetry-pipeline §3)
  classes:
    - {class: PRIORITY_CLASS_P0, bytes_per_second: 12288, burst_bytes: 4194304}
    - {class: PRIORITY_CLASS_P1, bytes_per_second: 8192, burst_bytes: 2097152}
    - {class: PRIORITY_CLASS_P2, bytes_per_second: 8192, burst_bytes: 2097152}
    - {class: PRIORITY_CLASS_P3, bytes_per_second: 4096, burst_bytes: 1048576, min_share: 0.05}
span_rules:
  - {name: span_error, class: PRIORITY_CLASS_P0, status_error: true}
  - name: tms_unknown_outcome
    class: PRIORITY_CLASS_P0
    attribute: {key: idf.tms.outcome, operator: ATTRIBUTE_OPERATOR_EQUALS, value: unknown}
  - name: idf_slow                 # пороги RPC из proto-опции (idf.observability.v1.trace)
    class: PRIORITY_CLASS_P1
    attribute: {key: idf.slow, operator: ATTRIBUTE_OPERATOR_EQUALS, value: "true"}
  - name: prediction_slow          # P-03: прогноз точки ≤ 1 с
    class: PRIORITY_CLASS_P1
    duration: {threshold: 1s, span_name_pattern: "^POST /v1/predict$", root_only: false}
  - name: rag_answer_slow          # P-04: рекомендация ≤ 15 с
    class: PRIORITY_CLASS_P1
    duration: {threshold: 14s, span_name_pattern: "^POST /v1/answer$"}
  - name: idf_critical
    class: PRIORITY_CLASS_P2
    attribute: {key: idf.critical, operator: ATTRIBUTE_OPERATOR_EQUALS, value: "true"}
  - name: kafka_redelivery         # повторная обработка события
    class: PRIORITY_CLASS_P2
    ottl: 'kind == SPAN_KIND_CONSUMER and attributes["idf.inbox.duplicate"] == true'
log_rules:
  - {name: log_error, class: PRIORITY_CLASS_P0, min_severity_number: 17}
  - {name: log_warn, class: PRIORITY_CLASS_P2, min_severity_number: 13}
standalone_logs:
  min_severity_number: 13
  queue_class: PRIORITY_CLASS_P2
  max_share_of_class: 0.25
failure_mode: FAILURE_MODE_PASSTHROUGH
```

Проверка набора: Σ классов = 12 + 8 + 8 + 4 = 32 КиБ/с = общий бюджет экземпляра; всплески ≥ 1 МиБ;
1 МиБ ≤ 64/4 МиБ. При изменении числа шлюзов или диска бюджет пересчитывается по формуле
[telemetry-pipeline.md §3](../04-infrastructure/telemetry-pipeline.md#3-хранилище-в-clickhouse) и публикуется новой версией.

## 5. Применение без перезапуска (ФТ-10) и приоритет источников

```mermaid
sequenceDiagram
  participant P as процессор (control)
  participant C as telemetry-console
  P->>C: GetActiveRuleSet(instance, known_version, checksum, wait=25s)
  alt без изменений 25 с
    C-->>P: not_modified
  else опубликована версия N
    C-->>P: active = N
    P->>P: rules.Compile(N)
    alt нарушения
      P->>C: ReportInstanceStatus(rejected_version=N, apply_error)
    else успешно
      P->>P: engine.SwapRules; запись cache_file (tmp + rename)
      P->>C: ReportInstanceStatus(applied_version=N, applied_at)
    end
  end
```

| Источник | Когда используется |
| --- | --- |
| Активная версия консоли | Получена и прошла `Compile` |
| `cache_file` | При старте, если файл читается, `checksum` совпадает и `Compile` успешна — до первого ответа консоли |
| Начальные правила из YAML | При старте без кеша; если консоль недоступна; если активной версии нет |

- Недоступность консоли не меняет действующую версию; повтор опроса — экспоненциально 1 с … 60 с.
- Отклонённая экземпляром версия не применяется; экземпляр остаётся на последней рабочей (НФТ «Надёжность»).
- Группы, открытые до смены, завершаются по своей версии (§4.10 [processor-design.md](processor-design.md)).

## 6. Сборка `otelcol-idf` (ocb)

`core/telemetry/builder-config.yaml` (версии компонентов — одна версия ядра/contrib, фиксируется при первой сборке):

```yaml
dist:
  name: otelcol-idf
  description: "OpenTelemetry Collector КГП с процессором priority"
  output_path: ./build/otelcol-idf
receivers:
  - gomod: go.opentelemetry.io/collector/receiver/otlpreceiver vX
exporters:
  - gomod: go.opentelemetry.io/collector/exporter/debugexporter vX
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/exporter/clickhouseexporter vY
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/exporter/loadbalancingexporter vY
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/exporter/prometheusexporter vY
processors:
  - gomod: go.opentelemetry.io/collector/processor/memorylimiterprocessor vX
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/processor/attributesprocessor vY
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor vY      # П3
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/processor/filterprocessor vY            # П4
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/processor/probabilisticsamplerprocessor vY
  - gomod: github.com/ISIT-coursework/IntelligentDelayForecasting/core/telemetry v0.0.0
    import: github.com/ISIT-coursework/IntelligentDelayForecasting/core/telemetry/processor/priorityprocessor
extensions:
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/extension/healthcheckextension vY
  - gomod: github.com/open-telemetry/opentelemetry-collector-contrib/extension/storage/filestorage vY
replaces:
  - github.com/ISIT-coursework/IntelligentDelayForecasting/core/telemetry => ../
```

Одна сборка содержит все сравниваемые политики П1–П5: различие прогонов — только конфигурация (НИР 3.5,
одинаковые образы). Версия сборки и `git commit` попадают в `service.version` внутренней телеметрии.
