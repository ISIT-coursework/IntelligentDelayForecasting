# 5. Данные и интеграции

## Хранилища

```mermaid
flowchart LR
  core[core] -->|чтение/запись, outbox| PG[(PostgreSQL<br/>источник истины)]
  PG -->|CDC| PEER[PeerDB] --> CH[(ClickHouse<br/>аналитика)]
  core -->|только чтение| CH
  core -->|оригиналы регламентов| S3[(SeaweedFS S3)]
  core <-->|события| KAFKA[[Kafka]]
  KAFKA <--> PY[Python: prediction, indexing]
  PY --> QD[(Qdrant)]
  RAG[RAG] --> QD
```

| Хранилище | Что хранит | Кто пишет |
| --- | --- | --- |
| PostgreSQL | Всё оперативное состояние: рейсы, прогнозы, ситуации, регламенты (метаданные), решения, операции, аудит, outbox/inbox | Только core, каждый модуль — свои таблицы с префиксом модуля |
| ClickHouse | Реплика для отчётов | PeerDB |
| SeaweedFS (S3) | Оригиналы файлов регламентов, неизменяемые | core |
| Kafka | Транспорт событий, не хранилище | core (через outbox), Python-сервисы |
| Qdrant | Векторный индекс фрагментов регламентов | Сервис индексации |
| ClickHouse телеметрии (`clickhouse-otel`, отдельный экземпляр) | Трассировки и журналы, 48 ч | OpenTelemetry Collector ([09-observability.md](09-observability.md)) |

Схема БД по модулям — [agents/04-infrastructure/postgres.md](agents/04-infrastructure/postgres.md).

## Топики Kafka

| Топик | Назначение |
| --- | --- |
| `idf.trip.events.v1` | План принят, снимок создан, факт посещения |
| `idf.forecast.prediction-requests.v1` / `prediction-results.v1` | Обмен с сервисом прогноза |
| `idf.forecast.events.v1` | Прогноз принят / недоступен |
| `idf.regulation.index-requests.v1` / `index-results.v1` | Обмен с сервисом индексации |
| `idf.regulation.events.v1` | Версия опубликована / снята |
| `idf.decision.events.v1` | Решение зафиксировано, состояние операции изменилось |
| `idf.monitoring.events.v1` | Ситуация открыта / изменила приоритет / закрыта |

Все события — protojson в общем конверте `EventEnvelope` (id события, тип, время, `correlation_id`).
Python-сервисам не нужен protobuf-рантайм.

## Внешние системы

| Система | Направление | Протокол | Контракт |
| --- | --- | --- | --- |
| ТМС → core | планы, факты, статусы операций | HTTP/JSON, API-ключ | `idf/integration/v1` (TmsIntegrationService) |
| core → ТМС | изменение плана, перенос приёмки, сверка | HTTP/JSON, API-ключ, `Idempotency-Key` | [`contracts/external/tms-outbound.openapi.yaml`](../contracts/external/tms-outbound.openapi.yaml) |
| Телематика → core | координаты | HTTP/JSON, API-ключ | `idf/integration/v1` (TelematicsIntegrationService) |
| ML-сервис | прогноз | HTTP `POST /v1/predict` (мост) или Kafka | `ml-rag/TruckDelayPrediction/openapi.json` |
| RAG | ответы и поиск по регламентам | HTTP `/v1/answer`, `/v1/search` | `ml-rag/RegulationsRAG/openapi.json` |
| Индексация | индексация версий регламентов | Kafka | `idf/events/v1/regulation_events.proto` |
| Мессенджер | уведомления (опционально) | HTTP | — |

Подробно — [agents/02-contracts/external-integrations.md](agents/02-contracts/external-integrations.md).

## Время

Всё время хранится в UTC. Время из источников обязано содержать смещение или часовой пояс; исходное
значение и пояс сохраняются рядом (`SourceTime`), чтобы показать диспетчеру местное время точки.
