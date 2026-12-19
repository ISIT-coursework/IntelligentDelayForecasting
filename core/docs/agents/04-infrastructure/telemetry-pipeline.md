# Конвейер телеметрии: Collector, хранилище, просмотр

Как трассировки, журналы и метрики попадают от сервисов КГП в хранилище и к инженеру.
Источники данных — [tracing.md](tracing.md). Процессор приоритизации — [../06-telemetry-module/](../06-telemetry-module/README.md).

Принцип (D-28): на стенде H1 работает **та же двухуровневая топология, что и на стенде ВКР в Kubernetes**.
Масштабирование — увеличение числа шлюзов, без изменения конфигурации сервисов.

## 1. Состав

| Компонент | Образ / сборка | Экземпляров на H1 | Роль |
| --- | --- | --- | --- |
| `otelcol-agent` | `otelcol-idf` (та же сборка) | 1 | Приём OTLP от сервисов, `memory_limiter`, маршрутизация по TraceID на шлюзы |
| `otelcol-gateway` | `otelcol-idf` — собственная сборка через ocb (`core/telemetry/builder-config.yaml`) | 2 | Приоритизация и вытеснение (`priority`), экспорт |
| `clickhouse-otel` | clickhouse/clickhouse-server, **отдельный экземпляр** | 1 | Хранилище трассировок и журналов (TTL) |
| `prometheus` | prom/prometheus | 1 | Метрики core, Collector, консоли; exemplars |
| `grafana` | grafana/grafana + `grafana-clickhouse-datasource` | 1 | Просмотр трассировок, журналов, метрик и аналитики |
| `telemetry-console` | `core/telemetry/console` | 1 | Правила процессора, история версий, панель контроля |

Почему ClickHouse, а не Jaeger/Tempo, и почему отдельный экземпляр — D-22 в [decisions.md](../01-system/decisions.md).

```mermaid
flowchart LR
  core[core-api ×2, core-worker] -- OTLP gRPC 4317 --> ag
  py[prediction / rag / indexing] -- OTLP --> ag
  ag[otelcol-agent<br/>memory_limiter → load_balancing<br/>routing_key: traceID] --> gw1 & gw2
  subgraph gws[otelcol-gateway ×N]
    gw1[gateway-1<br/>memory_limiter → redact → priority → clickhouse]
    gw2[gateway-2<br/>…]
  end
  gw1 & gw2 --> ch[(clickhouse-otel, БД otel)]
  gw1 & gw2 <-. правила / отчёт .-> con[telemetry-console]
  prom[Prometheus] -. scrape .-> core & ag & gw1 & gw2 & con
  graf[Grafana] --> ch & prom
  con -. PromQL .-> prom
```

## 2. Конфигурация на H1

### 2.1 Агент (`core/deploy/otelcol/agent.yaml`)

```yaml
extensions:
  health_check: {endpoint: 0.0.0.0:13133}
receivers:
  otlp:
    protocols:
      grpc: {endpoint: 0.0.0.0:4317, max_recv_msg_size_mib: 8}
      http: {endpoint: 0.0.0.0:4318}
processors:
  memory_limiter: {check_interval: 1s, limit_mib: 200, spike_limit_mib: 40}   # контейнер 256 МиБ
exporters:
  loadbalancing:                      # в новых версиях тип называется load_balancing — сверить с версией сборки
    routing_key: traceID              # спаны и журналы одного TraceID — на один шлюз
    protocol:
      otlp:
        tls: {insecure: true}
        sending_queue: {enabled: true, queue_size: 2000}
        retry_on_failure: {enabled: true, max_elapsed_time: 60s}
    resolver:
      dns: {hostname: otelcol-gateway, port: 4317, interval: 10s}   # все A-записи сервиса compose
  otlp/metrics:
    endpoint: otelcol-gateway:4317
    tls: {insecure: true}
service:
  extensions: [health_check]
  telemetry:
    metrics: {level: detailed, readers: [{pull: {exporter: {prometheus: {host: 0.0.0.0, port: 8888}}}}]}
  pipelines:
    traces:  {receivers: [otlp], processors: [memory_limiter], exporters: [loadbalancing]}
    logs:    {receivers: [otlp], processors: [memory_limiter], exporters: [loadbalancing]}
    metrics: {receivers: [otlp], processors: [memory_limiter], exporters: [otlp/metrics]}
```

Агент не отбирает данные: только защищает память и маршрутизирует. Журналы без TraceID распределяются
по шлюзам равномерно.

### 2.2 Шлюз (`core/deploy/otelcol/gateway.yaml`)

```yaml
extensions:
  health_check: {endpoint: 0.0.0.0:13133}
  file_storage/queue: {directory: /var/lib/otelcol/queue, create_directory: true}

receivers:
  otlp:
    protocols:
      grpc: {endpoint: 0.0.0.0:4317, max_recv_msg_size_mib: 8}

processors:
  memory_limiter:                     # всегда первым
    check_interval: 1s
    limit_mib: 400                    # контейнер 512 МиБ
    spike_limit_mib: 80               # 20 % лимита, задан явно
  attributes/redact:                  # вторая линия защиты (первая — SDK)
    actions:
      - {key: http.request.header.authorization, action: delete}
      - {key: db.query.parameters, action: delete}
      - {key: url.query, action: delete}
  priority:                           # процессор модуля, ОДИН экземпляр на traces и logs
    initial_rule_set_file: /etc/otelcol/ruleset.idf.yaml
    control:
      endpoint: telemetry-console:9190
      token: ${env:TELCON_COLLECTOR_TOKEN}
      instance_id: ${env:HOSTNAME}
      poll_wait: 25s
      report_interval: 15s
      cache_file: /var/lib/otelcol/ruleset.cache.json
    export_timeout: 60s
    decision_log:
      enabled: false                  # true на стенде эксперимента
      path: /var/lib/otelcol/decisions.jsonl

exporters:
  clickhouse:
    endpoint: tcp://clickhouse-otel:9000?dial_timeout=10s&compress=lz4
    database: otel
    username: otel_writer
    password: ${env:OTEL_CLICKHOUSE_PASSWORD}
    create_schema: true
    traces_table_name: otel_traces
    logs_table_name: otel_logs
    ttl: 48h
    timeout: 10s
    sending_queue:
      enabled: true
      storage: file_storage/queue
      sizer: bytes
      queue_size: 33554432            # 32 МиБ
      num_consumers: 2
      block_on_overflow: false        # переполнение — ошибка процессору, он решает сам
    retry_on_failure:
      enabled: true
      initial_interval: 1s
      max_interval: 30s
      max_elapsed_time: 300s
  prometheus:                         # OTLP-метрики Python-сервисов
    endpoint: 0.0.0.0:8889

service:
  extensions: [health_check, file_storage/queue]
  telemetry:
    metrics:
      level: detailed
      readers:
        - pull: {exporter: {prometheus: {host: 0.0.0.0, port: 8888}}}
    logs: {level: info, encoding: json}
  pipelines:
    traces:
      receivers: [otlp]
      processors: [memory_limiter, attributes/redact, priority]
      exporters: [clickhouse]
    logs:
      receivers: [otlp]
      processors: [memory_limiter, priority]
      exporters: [clickhouse]
    metrics:
      receivers: [otlp]
      processors: [memory_limiter]
      exporters: [prometheus]
```

Правила:

- Процессоры, меняющие **состав** трассировки (`filter`, `tail_sampling`, `probabilistic_sampler`), до `priority`
  НЕ ставятся: они удаляют признаки значимости (НИР, 2.2). Отсев служебных маршрутов выполняется в SDK
  (`/healthz`, `/readyz`, `/metrics`, `/swagger` не трассируются).
- `batch` не используется (устарел); пакетирование — в `sending_queue` экспортёра.
- Начальная версия правил — [ruleset.idf.yaml](../06-telemetry-module/rules-and-config.md#4-набор-правил-кгп-по-умолчанию);
  активная версия из консоли имеет приоритет. Все шлюзы получают одну и ту же активную версию.
- `file_storage/queue` — отдельный том на каждую реплику шлюза (`otelcol-gateway-N-queue`).

### 2.3 Масштабирование шлюзов

```bash
docker compose up -d --scale otelcol-gateway=3
```

- Агент узнаёт новые реплики через DNS за `interval` (10 с). Пока кольцо маршрутизации перестраивается,
  части трассировок, начатых до изменения, могут попасть на разные шлюзы (НИР, 2.5): масштабирование выполняется
  вне замеров, а неполные трассировки этого периода видны как `late_items{outcome="cache_miss"}`.
- **Бюджет в правилах задаётся на экземпляр.** Общий поток записи = N × `total_bytes_per_second`. При изменении N
  публикуется новая версия правил с пересчитанным бюджетом (§3, формула).
- Предел одного шлюза определяется процессором и `memory_limiter`; агент масштабируется так же
  (`--scale otelcol-agent`) при наличии балансировки перед ним (в Kubernetes — DaemonSet).

## 3. Хранилище в ClickHouse

| Параметр | Значение |
| --- | --- |
| Экземпляр | `clickhouse-otel`, отдельный от аналитического `clickhouse`: запись телеметрии не влияет на отчёты (P-10), экземпляры масштабируются и обновляются независимо |
| БД | `otel`; таблицы `otel_traces`, `otel_logs` создаёт экспортёр (`create_schema: true`) |
| Пользователь записи | `otel_writer`: `INSERT, CREATE TABLE, SELECT` на `otel.*`; `async_insert=1` |
| Чтение | `grafana_reader` на обоих экземплярах: `SELECT` на `otel.*` и `idf_analytics.*` |
| Срок хранения | TTL 48 ч (стенд), PH-05 |

Бюджет выходного потока ограничен диском. При сжатии ClickHouse 6–10× поток сериализованного OTLP `B` байт/с
занимает за TTL `T` около `B · T / 8` байт. Для диска телеметрии `D` и `N` шлюзов:

```
total_bytes_per_second (на шлюз) ≈ 8 · D / (T · N)
D = 2 ГиБ, T = 48 ч, N = 2  →  ≈ 48 КиБ/с; в правилах 32 КиБ/с на шлюз (запас 1,5×)
```

Диск 20 ГБ (PH-05) теперь — главное ограничение контура: см. G-13 в [open-questions.md](../05-delivery/open-questions.md).
Размер БД `otel` контролирует алерт `TelemetryDiskBudget`.

## 4. Prometheus и Grafana

| Цель scrape | Обнаружение | Интервал |
| --- | --- | --- |
| core (все экземпляры обеих ролей) | `dns_sd_configs`: `core-api`, `core-worker`, порт 9100 | 15 с |
| otelcol-agent, otelcol-gateway (внутренняя телеметрия + метрики процессора) | `dns_sd_configs`, порт 8888 | 15 с |
| OTLP-метрики Python-сервисов | `dns_sd_configs`: `otelcol-gateway`, порт 8889 | 15 с |
| telemetry-console | статически, `telemetry-console:9191` | 30 с |

Обнаружение через DNS: новые реплики попадают в мониторинг без правки конфигурации. Prometheus:
`--storage.tsdb.retention.time=7d`, `--enable-feature=exemplar-storage`.

Grafana (provisioning в `core/deploy/grafana/`): источники `ClickHouse otel`, `ClickHouse analytics`, `Prometheus`;
панели:

| Панель | Содержание |
| --- | --- |
| КГП — API | RED по RPC и по экземплярам, p95 против P-01…P-10, exemplars → трассировка |
| КГП — outbox и Kafka | `idf_outbox_lag_seconds`, лаг потребителей по партициям, DLQ |
| КГП — операции ТМС | Переходы состояний, UNKNOWN, истёкшие аренды, длительность сверки |
| Ситуация | Переменная `correlation_id`: все трассировки и журналы ситуации из `otel_traces`/`otel_logs` |
| Ресурсы | CPU и память контейнеров (cAdvisor) против лимитов §6 |
| Collector и процессор приоритизации | Те же ряды, что в консоли ([control-plane.md](../06-telemetry-module/control-plane.md#5-панель-контроля)), по шлюзам |

Алерты (Prometheus rules, `core/deploy/prometheus/alerts.yaml`):

| Алерт | Условие |
| --- | --- |
| `OutboxLagHigh` | `idf_outbox_lag_seconds > 60` 5 мин |
| `TmsUnknownStuck` | `idf_tms_operations_unknown > 0` 15 мин |
| `KafkaDlqGrowth` | `increase(idf_kafka_dlq_total[10m]) > 0` |
| `CoreInstanceDown` | `up{job=~"core-.*"} == 0` 2 мин |
| `CollectorRefusing` | `rate(otelcol_receiver_refused_spans_total[5m]) > 0` на агенте или шлюзе |
| `PriorityP0Loss` | вытеснение или отказ групп P0 (`…groups_rejected_total{class="P0"}`, `…groups_dropped_total{class="P0"}`) > 0 |
| `PriorityRulesStale` | экземпляр не применил активную версию 5 мин (по консоли) |
| `TelemetryDiskBudget` | размер БД `otel` > 2 ГиБ |
| `ContainerNearLimit` | память контейнера > 90 % лимита 10 мин |

## 5. Сеть (дополнение к 4.3)

| Код | Инициатор → назначение | Протокол / порт |
| --- | --- | --- |
| NET-18 | core, prediction, rag, indexing → otelcol-agent | OTLP gRPC / TCP 4317 (внутр.) |
| NET-19 | otelcol-agent → otelcol-gateway (все реплики) | OTLP gRPC / TCP 4317 (внутр.) |
| NET-20 | otelcol-gateway → clickhouse-otel | Native / TCP 9000 (внутр.) |
| NET-21 | otelcol-gateway → telemetry-console | gRPC / TCP 9190 (внутр.) |
| NET-22 | Prometheus → core 9100, otelcol 8888/8889, console 9191, cAdvisor 8080 | HTTP (внутр.) |
| NET-23 | Grafana → clickhouse-otel 8123, clickhouse 8123, Prometheus 9090 | HTTP (внутр.) |
| NET-24 | Рабочее место инженера → proxy 443 → Grafana `/grafana/`, консоль `/telemetry/` | HTTPS; доступ только из `ops_allowed_cidrs` |

## 6. Ресурсы на H1 (6 vCPU, 16 ГБ — D-27)

Лимиты памяти — гарантируемые потолки: их сумма не превышает 14 ГБ, остальное — ОС и страничный кеш.
Лимиты CPU — потолки, их сумма может превышать 6; при конкуренции приоритет задаётся `cpu_shares`
(выше у `core-api`, `postgres`, `otelcol-agent`).

| Сервис | Экз. | Память на экз. | CPU на экз. | Сервис | Экз. | Память на экз. | CPU на экз. |
| --- | --- | --- | --- | --- | --- | --- | --- |
| proxy | 1 | 128 МБ | 0,5 | rag | 1 | 1 536 МБ | 2 |
| core-api | 2 | 384 МБ | 1,5 | indexing | 1 | 768 МБ | 1 |
| core-worker | 1 | 384 МБ | 1 | tms-simulator | 1 | 128 МБ | 0,25 |
| postgres | 1 | 1 536 МБ | 2 | otelcol-agent | 1 | 256 МБ | 0,5 |
| kafka | 1 | 1 024 МБ | 1 | otelcol-gateway | 2 | 512 МБ | 1 |
| clickhouse (аналитика) | 1 | 1 280 МБ | 1,5 | clickhouse-otel | 1 | 1 024 МБ | 1 |
| peerdb | 1 | 768 МБ | 0,5 | prometheus | 1 | 512 МБ | 0,5 |
| seaweedfs | 1 | 512 МБ | 0,5 | grafana | 1 | 256 МБ | 0,5 |
| qdrant | 1 | 768 МБ | 1 | telemetry-console | 1 | 128 МБ | 0,25 |
| prediction | 1 | 768 МБ | 1 | cadvisor | 1 | 128 МБ | 0,25 |
| web | 1 | 64 МБ | 0,25 | | | | |

**Итого ≈ 13,4 ГБ** памяти. Запас ≈ 2,5 ГБ: ОС, страничный кеш, третий экземпляр `core-api` или шлюза.
`postgres.max_conns` = 20 на экземпляр core → 60 соединений при 3 экземплярах; `max_connections` PostgreSQL = 100.

## 7. Стенд эксперимента ВКР (Kubernetes)

Методика НИР (раздел 3.5) требует одинаковых `requests/limits` для сравниваемых политик и нескольких реплик.
Топология совпадает с H1 (§1), меняется только способ развёртывания.

```mermaid
flowchart LR
  gen[Генератор нагрузки<br/>сценарии С1–С4] --> app[КГП: core-api, core-worker,<br/>симуляторы, Python-сервисы]
  app -- OTLP --> ag[agent DaemonSet<br/>memory_limiter → load_balancing]
  ag -- routing_key: traceID --> gw[gateway StatefulSet ×2<br/>otelcol-idf: политика П1…П5]
  gw --> tx[toxiproxy<br/>замедление записи] --> ch[(ClickHouse otel)]
  app -. ground truth JSONL .-> v[telverify]
  ch --> v
  gw -. метрики .-> prom[Prometheus]
```

- Агент: резолвер `k8s` по headless-сервису шлюза вместо `dns`; остальное — как в §2.1.
- Шлюз: варианты конфигурации П1 (без отбора), П2 (SDK `traceidratio`), П3 (`tail_sampling` с теми же
  признаками), П4 (`filter`), П5 (`priority`) — файлы `core/telemetry/deploy/k8s/policies/p{1..5}.yaml`.
- Состав реплик фиксирован на время прогона (НИР, 2.5).
- КГП как нагружаемое приложение: С1 — демо-набор + телематика; С2 — пакетный импорт 1 000 рейсов
  (P-08); С3 — замедление ClickHouse через toxiproxy; С4 — отказы симулятора ТМС и ML (рост P0).
  Подробно — [verification.md](../06-telemetry-module/verification.md).
