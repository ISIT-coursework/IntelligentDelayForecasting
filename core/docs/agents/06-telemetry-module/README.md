# Модуль приоритизации и динамического вытеснения телеметрии

Спецификация для реализации модуля из НИР «Разработка модуля приоритизации и динамического вытеснения
данных телеметрии в OpenTelemetry Collector при ограниченных ресурсах» (ВКР). Модуль — часть контура
наблюдаемости КГП и одновременно самостоятельный продукт: он не зависит от кода core и применим к любому
приложению с OpenTelemetry SDK.

## 1. Задача

При дефиците памяти и пропускной способности канала записи сохранять **целиком** значимые трассировки
и связанные с ними журналы, освобождая место за счёт менее важных групп. Штатные механизмы Collector
(`memory_limiter`, `sending_queue`) ограничивают ресурсы, но не сравнивают ценность данных.

## 2. Границы

| Входит | Не входит |
| --- | --- |
| Процессор `priority`: группировка по TraceID, классификация P0–P3, приоритетный буфер, вытеснение, бюджеты выхода, кеш решений | Приём OTLP (receiver), долговременное хранение, отображение дерева вызовов |
| Общая проверка правил (`rules.Compile`) для процессора и консоли | Подтверждение записи в хранилище (передача следующему компоненту ≠ запись) |
| Консоль: редактор и проверка правил, публикация без перезапуска, история, откат, экземпляры, панель контроля | Метрики приложений (остаются в Prometheus) |
| Сборка `otelcol-idf` через ocb, конфигурации H1 и Kubernetes | Изменение кода OpenTelemetry Collector |
| Инструмент сверки `telverify` и методика эксперимента | |

## 3. Состав

```mermaid
flowchart TB
  subgraph col[otelcol-idf — экземпляр шлюза]
    direction LR
    tp[traces pipeline] --> eng
    lp[logs pipeline] --> eng
    subgraph eng[priority: общий engine]
      split[Сборка по TraceID] --> cls[Классификатор] --> buf[Приоритетный буфер P0–P3<br/>окно, вытеснение, режимы]
      buf --> disp[Диспетчер: token bucket по классам]
      cache[Кеш решений]
      ctl[Клиент управления]
    end
    disp --> exp[exporters]
  end
  ctl <-- gRPC: правила, отчёт --> con[telemetry-console<br/>API + SQLite + SPA]
  con -- PromQL --> prom[Prometheus]
  op([Инженер]) --> con
```

| Компонент | Спецификация |
| --- | --- |
| Процессор `priority` | [processor-design.md](processor-design.md) |
| Правила и конфигурация | [rules-and-config.md](rules-and-config.md) |
| Консоль и веб-интерфейс | [control-plane.md](control-plane.md) |
| Проверка: тесты, стенд, сверка | [verification.md](verification.md) |
| Контракты консоли | [`core/contracts/proto/idf/telemetry/v1`](../../../contracts/proto/idf/telemetry/v1) |
| Место в КГП | [../04-infrastructure/telemetry-pipeline.md](../04-infrastructure/telemetry-pipeline.md), источники признаков — [../04-infrastructure/tracing.md](../04-infrastructure/tracing.md) |

## 4. Термины

| Термин | Определение | В коде |
| --- | --- | --- |
| Группа | Все полученные спаны и журналы одного TraceID в пределах окна | `store.Group` |
| Самостоятельная запись | Запись журнала без TraceID; обслуживается отдельной единицей | `store.Group{standalone: true}` |
| Класс | P0 (ошибка) > P1 (медленно) > P2 (критично) > P3 (обычное) | `rules.Class` |
| Окно | `decision_wait` от первого полученного элемента группы | `Group.Deadline` |
| Готовая группа | Окно закрыто, ждёт разрешений бюджета | `StateReady` |
| Вытеснение | Удаление ранее принятой группы строго низшего класса ради входящей | `Evict` |
| Отказ | Входящая группа не принята (места нет, режим, размер) | `Reject` |
| Сброс | Принятая группа удалена целиком без вытеснения (переполнение, ошибка экспорта, остановка) | `Drop` |
| Решение | Итог группы: exported / evicted / rejected / dropped — хранится в кеше решений | `decisioncache.Entry` |
| Поздний элемент | Элемент группы, пришедший после решения | `late` |
| Бюджет | Скорость и всплеск в байтах на класс + общий предел | `bucket.Bucket` |

## 5. Раскладка кода (`core/telemetry`, отдельный Go-модуль)

```
core/telemetry/                                   module github.com/ISIT-coursework/IntelligentDelayForecasting/core/telemetry
├── go.mod                                        [есть]
├── gen/go/idf/telemetry/v1/                      [ген]  контракты консоли (buf.gen.telemetry.yaml)
├── gen/openapi/{telemetry.swagger.json,embed.go} [ген]/[есть]
├── builder-config.yaml                           [создать] манифест ocb → otelcol-idf
├── rules/                                        [создать] RuleSet ↔ YAML, Compile, классификатор — общий пакет
├── processor/priorityprocessor/                  [создать]
│   ├── metadata.yaml                             mdatagen: type=priority, stability=development, метрики
│   ├── config.go, factory.go, processor.go       Config, фабрика с общим engine, обёртки traces/logs
│   └── internal/
│       ├── engine/                               приём, вытеснение, окно, режимы, диспетчер
│       ├── store/                                группы, индексы по классам, учёт байтов
│       ├── bucket/                               token bucket
│       ├── decisioncache/                        LRU с TTL
│       ├── control/                              клиент консоли, дисковый кеш правил
│       └── decisionlog/                          JSONL-журнал решений (стенд)
├── console/                                      [создать]
│   ├── cmd/telemetry-console/main.go
│   ├── internal/{domain,app,adapters/sqlite,adapters/prometheus,transport/grpc,server}
│   ├── migrations/                               goose (SQLite)
│   └── web/                                      SPA: React + TypeScript, клиент из telemetry.swagger.json
├── cmd/telverify/                                [создать] сверка ground truth ↔ хранилище, Kзн, Kлог, R, V
├── deploy/
│   ├── docker/{Dockerfile.otelcol,Dockerfile.console}
│   └── k8s/                                      kustomize: agent, gateway, policies/p1..p5, clickhouse, toxiproxy, prometheus
└── Makefile                                      otelcol-build, console-build, web-build, test, bench
```

Правила зависимостей (depguard): `rules` не импортирует `processor` и `console`; `console` не импортирует
`processor`; `processor/.../internal/*` не импортирует `console`. Модуль `core/telemetry` не импортирует
`core/golang` и наоборот.

## 6. Требования НИР → проектные решения

| Код | Требование (НИР, табл. 10–11) | Где решено | Проверка |
| --- | --- | --- | --- |
| ФТ-01 | Трассировки и журналы из конвейеров с OTLP | processor-design §2 (общий engine) | verification §2 T-01 |
| ФТ-02 | Группировка по TraceID в окне | processor-design §3, §4.1 | T-02 |
| ФТ-03 | Статус, длительность, атрибуты, уровень журнала | rules-and-config §2, processor-design §4.2 | T-03 |
| ФТ-04 | ≥ 4 класса с отдельными бюджетами | rules-and-config §2, processor-design §4.6 | T-04 |
| ФТ-05 | Вытеснение целых групп низшего класса по старшинству | processor-design §4.3 | T-05 |
| ФТ-06 | Без частичной выгрузки | processor-design §4.4, §4.7 | T-06 |
| ФТ-07 | Доля фоновой выборки P3 | processor-design §4.6 (`min_share`) | T-07 |
| ФТ-08 | Решение для поздних спанов | processor-design §4.8 | T-08 |
| ФТ-09 | Счётчики по классам, заполнение буфера | processor-design §7 | T-09 |
| ФТ-10 | Проверка и применение правил без перезапуска | rules-and-config §5, control-plane §3 | T-10 |
| ФТ-11 | Редактор, проверка, показатели, история | control-plane §4–§5 | T-11 |
| НФТ «Память» | Буфер в байтах, контроль RSS | processor-design §5 | verification §3 |
| НФТ «Производительность» | CPU относительно `tail_sampling` | — | verification §3 (бенчмарки) |
| НФТ «Надёжность» | Режим при сбое, последняя рабочая конфигурация | processor-design §6, rules-and-config §5 | T-12 |
| НФТ «Совместимость» | YAML, сборка через ocb | rules-and-config §1, §6 | CI `otelcol-build` |
| НФТ «Масштабируемость» | Несколько реплик, один TraceID — одному обработчику | telemetry-pipeline §7 | стенд |
| НФТ «Наблюдаемость» | Показатели без TraceID в метках | processor-design §7 | T-09 |
| НФТ «Воспроизводимость» | Версии сборки и правил, параметры прогонов | verification §4.4 | протокол |

## 7. Порядок реализации

1. `rules` (модель, YAML, Compile, классификатор) — без зависимостей от Collector, кроме OTTL.
2. `processor/…/internal/{store,bucket,decisioncache}` — чистые структуры с unit-тестами.
3. `engine` — алгоритм §4 processor-design на фейковых часах и `consumertest.TracesSink`.
4. Фабрика и обёртки, `metadata.yaml`, сборка `otelcol-idf` через ocb, конфигурация H1.
5. Консоль: SQLite, use case, gRPC + gateway, клиент управления в процессоре.
6. SPA консоли.
7. `telverify`, манифесты Kubernetes, прогоны С1–С4.
