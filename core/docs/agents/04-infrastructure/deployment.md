# Развёртывание (стенд H1)

Один узел 4 vCPU / 8 ГБ / 20 ГБ (PH-01, PH-05). `core/deploy/docker-compose.yaml`.

| Сервис | Образ | Порт (внутр.) | Том | Лимит памяти (ориентир) |
| --- | --- | --- | --- | --- |
| `proxy` | caddy или nginx | 443 → core:8080 (наружу) | certs | 64 МБ |
| `core` | собирается из `core/golang` (multi-stage, distroless) | 8080 HTTP, 9090 gRPC, 9100 metrics | — | 256 МБ |
| `postgres` | postgres:17 (`wal_level=logical`) | 5432 | `pgdata`, `/backup` (отдельный, PH-10) | 1 ГБ |
| `kafka` | apache/kafka (KRaft, 1 узел) | 9092 | `kafkadata` | 1 ГБ |
| `clickhouse` | clickhouse/clickhouse-server | 9000 | `chdata` | 1 ГБ |
| `peerdb` | peerdb (server + flow worker) | — | — | 768 МБ |
| `seaweedfs` | chrislusf/seaweedfs (`server -s3`) | 8333 | `swdata` | 256 МБ |
| `qdrant` | qdrant/qdrant | 6333 | `qdrantdata` | 512 МБ |
| `prediction` | `ml-rag/TruckDelayPrediction` | 8001 | — | 512 МБ |
| `rag` | `ml-rag/RegulationsRAG` | 8000 | — | 1,5 ГБ |
| `indexing` | сервис индексации (команда ML/RAG) | — | — | по факту |
| `tms-simulator` | симулятор ТМС (отдельный проект) | 8090 | — | 128 МБ |

`training` запускается отдельно и не одновременно с приёмочными замерами (ТЗ 3.2.4.4).

## Порядок первого запуска (S-05 ≤ 30 мин)

```sh
cp core/deploy/.env.example core/deploy/.env           # заполнить секреты
docker compose -f core/deploy/docker-compose.yaml up -d postgres kafka clickhouse seaweedfs qdrant
core/deploy/kafka/create-topics.sh
docker compose run --rm core migrate up
docker compose up -d core prediction rag indexing peerdb tms-simulator proxy
docker compose exec peerdb psql … -f /deploy/peerdb/mirror.sql
docker compose exec clickhouse clickhouse-client --queries-file /deploy/clickhouse/init/001_views.sql
docker compose run --rm core import demo                # синтетический набор (S-07)
```

## Переменные окружения core (обязательные на стенде)

`IDF_POSTGRES__DSN`, `IDF_S3__ACCESS_KEY`, `IDF_S3__SECRET_KEY`, `IDF_CLICKHOUSE__DSN`,
`IDF_DECISION__TMS__API_KEY`, (опц.) `IDF_KAFKA__SASL__PASSWORD`, `IDF_NOTIFICATION__TELEGRAM__BOT_TOKEN`.

## Миграции (S-09)

Перед выпуском миграции проверяются на копии контрольной БД: `pg_restore` в временную БД → `core migrate up` →
e2e-набор. Откат версии приложения не откатывает данные (ТЗ 3.2.4.4); `migrate down` — только для разработки.
