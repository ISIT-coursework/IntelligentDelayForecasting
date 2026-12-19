# core — backend системы прогнозирования задержек (КГП)

`core` — серверная часть «Интеллектуальной системы прогнозирования задержек грузовых перевозок».
Она принимает рейсы из ТМС и координаты из телематики, запрашивает прогноз задержки у ML-сервиса,
собирает приоритетную очередь проблемных рейсов для диспетчера, подбирает рекомендации по регламентам
получателей через RAG, фиксирует решение диспетчера и надёжно передаёт его в ТМС.

Этот каталог — **обзор для людей**: что за система, из чего она состоит и как работает.
Детальная нормативная спецификация для реализации — в [agents/](agents/README.md). Обзор веб-приложения —
[core/typescript/README.md](../typescript/README.md).

## Оглавление

| # | Документ | О чём |
| --- | --- | --- |
| 1 | [01-overview.md](01-overview.md) | Назначение, пользователи, границы системы, стек |
| 2 | [02-architecture.md](02-architecture.md) | Модульный монолит, API-гейтвей, слои clean architecture |
| 3 | [03-modules.md](03-modules.md) | Модули (bounded contexts) и их связи |
| 4 | [04-scenarios.md](04-scenarios.md) | Ключевые сценарии в виде диаграмм последовательности |
| 5 | [05-data-and-integrations.md](05-data-and-integrations.md) | PostgreSQL, Kafka, ClickHouse + PeerDB, S3, внешние системы |
| 6 | [06-reliability-security.md](06-reliability-security.md) | Идемпотентность, outbox, неизвестный исход, доступ, секреты |
| 7 | [07-contracts-and-api.md](07-contracts-and-api.md) | Protobuf-контракты, генерация, как вызывать API |
| 8 | [08-roadmap.md](08-roadmap.md) | Этапы реализации и открытые вопросы |
| 9 | [09-observability.md](09-observability.md) | Трассировка, Collector, Grafana и модуль приоритизации телеметрии (ВКР) |

## Где что лежит

```
core/
├── contracts/   proto-контракты (источник API, событий и правил доступа) + OpenAPI обмена с ТМС
├── golang/      Go-модуль: сгенерированный код (gen/), далее — реализация (internal/, cmd/)
├── telemetry/   Go-модуль модуля приоритизации телеметрии: процессор Collector и консоль правил
├── typescript/  веб-приложение диспетчера и аналитика (обзор — typescript/README.md)
├── docs/        эта документация; docs/agents — спецификация для реализации
└── Makefile     генерация контрактов, сборка, тесты
```

Быстрый старт с контрактами:

```bash
make -C core proto-generate
```

Исходные материалы проекта: ТЗ — `sprint 2/3.2-technical-specification.md`, требования —
`sprint 2/sources/3.1-requirements.md`, C4-модель — `sprint 2/4.1/`, ML и RAG — `ml-rag/`.
