# Развёртывание (стенд H1)

Один узел **6 vCPU / 16 ГБ / 20 ГБ** (D-27; PH-05 для диска). `core/deploy/docker-compose.yaml`.
Лимиты памяти и CPU каждого сервиса и их обоснование — [telemetry-pipeline.md](telemetry-pipeline.md) §6
(единая таблица ресурсов стенда, итого ≈ 13,4 ГБ).

| Сервис | Образ | Экз. | Порт (внутр.) | Том |
| --- | --- | --- | --- | --- |
| `proxy` | caddy или nginx | 1 | 443 наружу: `/v1/`, `/swagger/` → `core-api` (round-robin); `/` → `web`; `/grafana/`, `/telemetry/` | certs |
| `web` | `web` (nginx-unprivileged со статикой SPA, `core/typescript/apps/web`) | 1 | 8080 → `/` | — |
| `core-api` | `core` (multi-stage, distroless), `serve --role api` | 2 | 8080 HTTP, 9090 gRPC, 9100 metrics | — |
| `core-worker` | тот же образ, `serve --role worker` | 1 | 8080 (только служебные маршруты), 9100 metrics | — |
| `postgres` | postgres:17 (`wal_level=logical`, `max_connections=100`) | 1 | 5432 | `pgdata`, `/backup` (отдельный, PH-10) |
| `kafka` | apache/kafka (KRaft, 1 узел), топики по 6 партиций | 1 | 9092 | `kafkadata` |
| `clickhouse` | clickhouse/clickhouse-server — аналитика | 1 | 9000, 8123 | `chdata` |
| `clickhouse-otel` | clickhouse/clickhouse-server — телеметрия | 1 | 9000, 8123 | `chotel` |
| `peerdb` | peerdb (server + flow worker) | 1 | — | — |
| `seaweedfs` | chrislusf/seaweedfs (`server -s3`) | 1 | 8333 | `swdata` |
| `qdrant` | qdrant/qdrant | 1 | 6333 | `qdrantdata` |
| `prediction` | `ml-rag/TruckDelayPrediction` | 1 | 8001 | — |
| `rag` | `ml-rag/RegulationsRAG` | 1 | 8000 | — |
| `indexing` | сервис индексации (команда ML/RAG) | 1 | — | — |
| `tms-simulator` | симулятор ТМС (отдельный проект) | 1 | 8090 | — |
| `otelcol-agent` | `otelcol-idf` (ocb, `core/telemetry`), `agent.yaml` | 1 | 4317 OTLP, 8888, 13133 | — |
| `otelcol-gateway` | `otelcol-idf`, `gateway.yaml` | 2 | 4317, 8888, 8889, 13133 | очередь и кеш правил на реплику |
| `prometheus` | prom/prometheus | 1 | 9090 | `promdata` (7 дней) |
| `grafana` | grafana/grafana + clickhouse-datasource | 1 | 3000 → `/grafana/` | `grafanadata` |
| `telemetry-console` | `core/telemetry/console` | 1 | 9180 → `/telemetry/`, 9190 gRPC, 9191 | `teleconsole` (SQLite) |
| `cadvisor` | gcr.io/cadvisor/cadvisor | 1 | 8080 | — |

## Масштабирование (D-28)

| Что | Команда | Условие |
| --- | --- | --- |
| API core | `docker compose up -d --scale core-api=3` | proxy находит экземпляры по DNS сервиса; PostgreSQL ≤ 100 соединений (`20 × N` + резерв) |
| Фоновые задачи core | `--scale core-worker=2` | Потребители делят 6 партиций; задачи с advisory lock — один активный |
| Шлюзы телеметрии | `--scale otelcol-gateway=3` | Пересчитать бюджет правил на экземпляр ([telemetry-pipeline.md](telemetry-pipeline.md) §2.3) |
| Python-сервисы | `--scale prediction=2` | Сервисы без состояния; клиент core балансирует по DNS |

Prometheus обнаруживает новые экземпляры через DNS, Grafana показывает их без изменений панелей.
Перенос на несколько узлов (Kubernetes) не меняет конфигурацию сервисов: те же роли, адреса сервисов и
двухуровневый Collector (§7 telemetry-pipeline).

`training` запускается отдельно и не одновременно с приёмочными замерами (ТЗ 3.2.4.4).

## Порядок первого запуска (S-05 ≤ 30 мин)

```sh
cp core/deploy/.env.example core/deploy/.env           # заполнить секреты
docker compose -f core/deploy/docker-compose.yaml up -d postgres kafka clickhouse seaweedfs qdrant
core/deploy/kafka/create-topics.sh
docker compose run --rm core-worker migrate up
docker compose up -d clickhouse-otel
docker compose exec clickhouse-otel clickhouse-client --queries-file /deploy/clickhouse-otel/init/001_otel.sql  # БД otel, otel_writer, grafana_reader
docker compose up -d otelcol-gateway otelcol-agent telemetry-console prometheus grafana cadvisor
docker compose up -d core-api core-worker prediction rag indexing peerdb tms-simulator web proxy
docker compose exec peerdb psql … -f /deploy/peerdb/mirror.sql
docker compose exec clickhouse clickhouse-client --queries-file /deploy/clickhouse/init/001_views.sql
docker compose run --rm core-worker import demo                # синтетический набор (S-07)
```

## Переменные окружения core (обязательные на стенде)

`IDF_POSTGRES__DSN`, `IDF_S3__ACCESS_KEY`, `IDF_S3__SECRET_KEY`, `IDF_CLICKHOUSE__DSN`,
`IDF_DECISION__TMS__API_KEY`, (опц.) `IDF_KAFKA__SASL__PASSWORD`, `IDF_NOTIFICATION__TELEGRAM__BOT_TOKEN`.

Контур наблюдаемости: `OTEL_CLICKHOUSE_PASSWORD` (otelcol), `TELCON_COLLECTOR_TOKEN` (otelcol и консоль),
`TELCON_AUTH__OPERATOR_TOKENS`, `TELCON_AUTH__VIEWER_TOKENS`, `GF_SECURITY_ADMIN_PASSWORD`,
`GRAFANA_CLICKHOUSE_PASSWORD`. Python-сервисы: `OTEL_EXPORTER_OTLP_ENDPOINT=http://otelcol-agent:4317`,
`OTEL_SERVICE_NAME`.

## Миграции (S-09)

Перед выпуском миграции проверяются на копии контрольной БД: `pg_restore` в временную БД → `core migrate up` →
e2e-набор. Откат версии приложения не откатывает данные (ТЗ 3.2.4.4); `migrate down` — только для разработки.
