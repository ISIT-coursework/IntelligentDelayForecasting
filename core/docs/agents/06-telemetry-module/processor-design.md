# Процессор `priority`: устройство и алгоритм

Нормативно. Числа в примерах — из набора правил КГП по умолчанию ([rules-and-config.md](rules-and-config.md)).

## 1. Компонент Collector

| Свойство | Значение |
| --- | --- |
| Тип | `priority` (`component.MustNewType("priority")`) |
| Сигналы | traces, logs (metrics — не поддерживаются, фабрика их не регистрирует) |
| Стабильность | `development` (`metadata.yaml`, mdatagen) |
| Реализация | Собственные типы, реализующие `processor.Traces`/`processor.Logs` (НЕ `processorhelper`): данные передаются дальше асинхронно диспетчером |
| `Capabilities()` | `MutatesData: true` (входные пакеты разбираются и перемещаются) |
| Место в конвейере | После `memory_limiter` и процессоров, не меняющих состав; перед экспортёрами |

`ConsumeTraces`/`ConsumeLogs` возвращают `nil`, когда все части пакета приняты в буфер или переданы как поздние;
ошибку — только в режиме сбоя `FAILURE_MODE_REJECT` (retryable) или при остановке. Отказ отдельной группы
по правилам ошибкой НЕ является (это плановое решение, учитывается метрикой).

## 2. Общий engine для traces и logs

Связанный журнал должен попасть в ту же группу, что и спаны (НИР, 4.1). Поэтому фабрика хранит один
`engine` на `component.ID`:

```go
type factoryState struct {
    mu      sync.Mutex
    engines map[component.ID]*sharedEngine // счётчик ссылок: Start при первом, Shutdown при последнем
}
// createTraces(id): e := get(id); e.setNextTraces(next); return &tracesProc{e}
// createLogs(id):   e := get(id); e.setNextLogs(next);   return &logsProc{e}
```

- Один и тот же ID `priority` в pipelines traces и logs = одно состояние (как `sharedcomponent` в ядре Collector).
- Если pipeline logs отсутствует — журналы не поступают, engine работает только со спанами.
- Две реплики шлюза — два независимых engine; согласованность обеспечивает маршрутизация по TraceID до шлюза.

## 3. Структуры данных

```go
type Class uint8 // 0=P0 … 3=P3

type State uint8 // Open → Ready → Exporting; удаление из store = решение

type Piece struct {           // часть группы одного сигнала, как пришла
    Traces ptrace.Traces      // либо Logs
    Logs   plog.Logs
    Bytes  int64              // ProtoMarshaler.*Size + pieceOverhead (256 Б)
}

type Group struct {
    Key         GroupKey      // TraceID или случайный ключ самостоятельной записи
    Standalone  bool
    Seq         uint64        // порядок открытия (разрешение равных OpenedAt)
    OpenedAt    time.Time     // первый полученный элемент
    Deadline    time.Time     // OpenedAt + rules.Window.DecisionWait
    Rules       *rules.Compiled // версия правил фиксируется при открытии (ФТ-10)
    Class       Class
    Matched     []string      // имена сработавших правил (журнал решений)
    Traces, Logs []Piece
    Bytes       int64         // Σ Piece.Bytes + groupOverhead (512 Б)
    State       State
    TracesSent  bool          // для повтора только журналов (§4.7)
    FirstExportAttempt time.Time
    NotBefore   time.Time     // пауза между попытками экспорта
    Late        bool          // группа открыта поздним элементом после истечения кеша
}

type Store struct {
    groups   map[GroupKey]*Group
    byClass  [4]*btree.BTreeG[*Group] // Open+Ready, упорядочены по (OpenedAt, Seq) — кандидаты вытеснения
    ready    [4]*list.List            // Ready, FIFO по моменту готовности
    standaloneReady *list.List        // очередь самостоятельных записей (§4.9)
    deadlines heap                    // Open, по Deadline
    used, capacity int64
}
```

Инварианты (проверяются в тестах после каждой операции, в сборке `-tags invariants` — и в рантайме):

1. `used == Σ Group.Bytes` по всем группам в `groups`.
2. Группа в `byClass[c]` ⇔ `State ∈ {Open, Ready}` и `Class == c`.
3. Группа в `ready[c]` ⇔ `State == Ready` и `Class == c`.
4. `used ≤ capacity` после завершения любой операции приёма.
5. Группа в состоянии `Exporting` не вытесняется и не меняет класс.

## 4. Алгоритм

### 4.1 Приём и разбиение

1. Вне блокировки: разобрать пакет по TraceID — для каждого `ResourceSpans/ScopeSpans/Span` (и записей журнала)
   собрать `ptrace.Traces` на TraceID, копируя resource и scope (`CopyTo`). Записи журнала без TraceID — по одной
   части на `ResourceLogs` (самостоятельные).
2. Вне блокировки: для каждой части вычислить `Bytes` и класс части (§4.2) по **текущей** версии правил.
3. Под блокировкой: для каждой части по порядку — §4.8 (решение уже есть?) → §4.4 (группа есть) или §4.3 (новая).

### 4.2 Классификация

- Класс части = минимальный класс среди сработавших правил (`span_rules` по каждому спану, `log_rules` по каждой
  записи); ни одно не сработало — P3.
- Класс группы = `min(Group.Class, класс части)`. Класс только повышается (P2 → P1 → P0), никогда не понижается.
- Если группа открыта на версии правил N, а часть классифицирована по версии M ≠ N, часть
  переклассифицируется по `Group.Rules` под блокировкой (редкий случай, только в момент смены правил).
- Переклассификация = перенос группы из `byClass[old]` в `byClass[new]` (и из `ready[old]` в конец `ready[new]`).
  Данные не копируются.
- Пример: спан `RecordDecision` (`idf.critical=true`) → P2; затем спан `tms.submit` со статусом ERROR → P0.

### 4.3 Новая группа и вытеснение

```
admitNew(piece, class):
  if mode == Failure                         -> §6
  if mode == Shedding && class == P3         -> reject(class, "shedding")
  need := piece.Bytes + groupOverhead
  if need > rules.Buffer.MaxGroupBytes       -> reject(class, "group_too_large")
  if capacity - used >= need                 -> insert(Open); return
  victims, freed := selectVictims(need - (capacity - used), class)
  if freed < need - (capacity - used)        -> reject(class, "buffer_full")   // никого не удаляем
  for v in victims: evict(v, by=class)                                        // решение evicted
  insert(Open)

selectVictims(deficit, incoming):
  for c := P3; c > incoming; c--:            // только строго низшие классы, начиная с самого низкого
    for g in byClass[c] ascending (OpenedAt, Seq):   // самые старые первыми
      victims += g; freed += g.Bytes
      if freed >= deficit: return
  return victims, freed                      // может не хватить
```

- Сначала проверяется суммарный объём кандидатов, только потом удаление (пример НИР: 2 КБ свободно,
  нужно 9 КБ, две старые P3 — 4 + 3 КБ → удалить обе; если второй кандидат P0 — отказ без удаления первой).
- Вытесненная группа удаляется целиком, её решение `evicted` записывается в кеш (§4.8).
- Группы в `Exporting` не являются кандидатами.

### 4.4 Рост принятой группы

```
append(g, piece, pieceClass):
  newClass := min(g.Class, pieceClass)
  if g.Bytes + piece.Bytes > MaxGroupBytes   -> drop(g, "group_too_large"); return   // целиком
  if capacity - used < piece.Bytes:
      victims, freed := selectVictims(deficit, newClass) без g
      if freed < deficit                     -> drop(g, "group_overflow"); return    // целиком (НИР 4.3)
      evict(victims)
  add piece; reclassify(g, newClass)
```

Частичной выгрузки нет: группа либо передаётся со всеми известными частями, либо удаляется целиком с решением
`dropped` — поздние части такой группы тоже отбрасываются.

### 4.5 Окно и режимы давления

- Таймер `tick` (100 мс): извлечь из `deadlines` группы с `Deadline ≤ now` → `State = Ready`, в конец `ready[Class]`.
  Готовая группа ещё принимает части (до начала экспорта) и может быть вытеснена.
- `Deadline` считается от первого элемента и не продлевается (окно ограничено, НИР 2.5).
- Режим по заполнению `fill = used / capacity` с гистерезисом:

| Из | Условие | В | Действие |
| --- | --- | --- | --- |
| Normal | `fill ≥ shed_high_watermark` | Shedding | новые группы P3 отклоняются (`shedding`) |
| Shedding | `fill ≤ shed_low_watermark` | Normal | штатный приём |
| любой | паника/нарушение инварианта | Failure | §6 |

### 4.6 Диспетчер и бюджеты

Один горутин-диспетчер. Разрешения — `bucket.Bucket{rate, burst, tokens}` в байтах для каждого класса и общий
`total` с `rate = total_bytes_per_second`, `burst = max(burst классов)`. Пополнение — по монотонным часам.

```
loop:
  wait(ready изменилась || пауза до ближайшего пополнения/NotBefore)
  c := pickClass()
  g := ready[c].Front()   // FIFO внутри класса, без обгона
  if g.NotBefore > now || !bucket[c].Has(g.Bytes) || !total.Has(g.Bytes): continue
  bucket[c].Take(g.Bytes); total.Take(g.Bytes); g.State = Exporting; remove from ready/byClass
  export(g)               // §4.7, вне блокировки

pickClass():
  // гарантированная доля: если share-счётчик P3 (и очереди самостоятельных) отстал
  if P3 есть готовые && served[P3]/served[all] < min_share[P3] && токены P3 есть -> P3
  иначе первый по старшинству класс P0..P3, у головы которого есть токены (без блокировки старшим без токенов)
```

- Группа больше `burst` класса никогда не получит разрешений — это исключено проверкой правил
  (`burst_below_max_group`).
- Неиспользованные токены не переходят между классами (резерв P0 сохраняется для ошибок).
- `served` — скользящее окно по последним 1 000 передачам.

### 4.7 Передача дальше

```
export(g):
  td := merge(g.Traces)  // MoveAndAppendTo всех частей
  if !g.TracesSent && td.SpanCount() > 0:
      err := nextTraces.ConsumeTraces(ctx(timeout=export_timeout), td)
      if err != nil -> onExportError(g, err); return
      g.TracesSent = true
  ld := merge(g.Logs)
  if ld.LogRecordCount() > 0:
      err := nextLogs.ConsumeLogs(ctx, ld); if err != nil -> onExportError(g, err); return
  decide(g, exported)

onExportError(g, err):
  refund tokens
  if consumererror.IsPermanent(err) -> drop(g, "export_failed")
  else if now - g.FirstExportAttempt > export_timeout -> drop(g, "export_timeout")
  else g.State = Ready; g.NotBefore = now + backoff(100мс … 5 с); вернуть в НАЧАЛО ready[g.Class]
```

Части не копируются повторно: при повторе передаются те же `ptrace`/`plog` (объекты перемещены в `td`/`ld` и
сохраняются в группе до решения). Успешная передача освобождает `g.Bytes`.

### 4.8 Поздние элементы и кеш решений

Кеш: LRU `TraceID → {Decision, Class, At}`, размер `decision_cache_max_entries`, срок `decision_cache_ttl`.
Записывается при `exported`, `evicted`, `rejected`, `dropped`.

| Решение в кеше | Поздний элемент |
| --- | --- |
| `exported` | Новая мини-группа `Ready` с классом из кеша (без окна), проходит бюджеты своего класса; `late_items{outcome="forwarded"}` |
| `evicted`, `rejected`, `dropped` | Отбрасывается; `late_items{outcome="dropped"}` |
| Нет записи, и самый ранний `start` спана старше `now − decision_wait` | Новая группа с `Late = true`; `late_items{outcome="cache_miss"}` |
| Нет записи иначе | Обычная новая группа |

Отклонённая из-за отказа (`rejected`) группа не получает второго шанса в пределах TTL — иначе в хранилище попадёт
её неполная часть.

### 4.9 Самостоятельные журналы

- Часть без TraceID — отдельная группа `Standalone` без окна (`Ready` сразу).
- Если `SeverityNumber ≥ standalone_logs.min_severity_number` — очередь `standaloneReady`, обслуживается
  бюджетом `queue_class` с собственным ограничением `max_share_of_class` (отдельный bucket со скоростью
  `rate(queue_class) × max_share`); класс для вытеснения — `queue_class`.
- Иначе — `ready[P3]` (фоновая доля).

### 4.10 Смена правил

`engine.SwapRules(compiled)` (атомарная замена указателя под блокировкой):

- новые группы открываются с новой версией; открытые и готовые группы сохраняют `Group.Rules`;
- бюджеты пересоздаются с новыми `rate/burst`, текущие токены = `min(old.tokens, new.burst)`;
- новая ёмкость меньше `used` — ничего не удаляется сразу: режим Shedding до снижения заполнения;
- новая `decision_wait` действует для новых групп;
- метрика `ruleset_version` и отчёт консоли обновляются после замены.

### 4.11 Остановка

1. Новые данные — ошибка `processor is shutting down` (retryable).
2. Все `Open` → `Ready`.
3. Передача в порядке классов P0 → P3 **без бюджетов** в пределах `shutdown_flush_timeout` (5 с).
4. Остаток — `dropped{reason="shutdown"}`; клиент управления сохраняет кеш правил.

## 5. Память

- Учёт ведётся в байтах сериализованного OTLP (`ProtoMarshaler.TracesSize/LogsSize`) + накладные константы на
  часть и группу. Это детерминированная величина для проверки ФТ-05/06.
- Фактический расход памяти pdata больше сериализованного (ориентир ×2–3). Поэтому `buffer.max_bytes` выбирается
  с запасом: для КГП 64 МиБ на шлюз при лимите `memory_limiter` 400 МиБ (контейнер 512 МиБ).
- Кеш решений: ≈ 64 Б на запись (200 000 записей ≈ 13 МиБ) — вне `max_bytes`, учитывается в RSS.
- Оценка нужного буфера (НИР, формула 8): `M ≈ r · T_ож · n̄ · s̄`. Для КГП: 30 трассировок/с × 30 с × 30 спанов ×
  ~600 Б ≈ 16 МиБ.

## 6. Сбой процессора

Каждая операция engine выполняется под `recover()`. Паника или нарушение инварианта:

1. `mode = Failure`, журнал Collector уровня ERROR со стеком, метрика `failure_mode_active = 1`, отчёт консоли.
2. Диспетчер останавливается; буфер не изменяется (данные остаются для диагностики дампом при остановке).
3. Входящие данные — по `failure_mode`: `PASSTHROUGH` — сразу `next.Consume*` (объём ограничивает только
   `memory_limiter`), `REJECT` — retryable-ошибка.
4. Выход из режима — только перезапуском экземпляра. Это осознанно: процессор с повреждённым состоянием
   не должен продолжать вытеснять данные.

## 7. Внутренняя телеметрия (ФТ-09, НФТ «Наблюдаемость»)

Метрики объявляются в `metadata.yaml` (mdatagen) и экспортируются внутренней телеметрией Collector с префиксом
`otelcol_processor_priority_`. Метки: `class` (`P0`…`P3`), `reason`, `signal`, `outcome`, `by_class`. **TraceID,
имена спанов и атрибуты данных в метках запрещены.**

| Метрика | Тип | Метки |
| --- | --- | --- |
| `items_received` | counter | `signal` |
| `groups_admitted` | counter | `class` |
| `groups_rejected` | counter | `class`, `reason` (`buffer_full`, `group_too_large`, `shedding`, `failure_mode`) |
| `groups_evicted` | counter | `class`, `by_class` |
| `evicted_bytes` | counter | `class` |
| `groups_dropped` | counter | `class`, `reason` (`group_overflow`, `group_too_large`, `export_failed`, `export_timeout`, `shutdown`) |
| `groups_exported` | counter | `class` |
| `exported_bytes` | counter | `class` |
| `class_transitions` | counter | `from`, `to` |
| `late_items` | counter | `signal`, `outcome` (`forwarded`, `dropped`, `cache_miss`) |
| `standalone_logs` | counter | `outcome` (`queued_protected`, `queued_background`, `exported`, `evicted`, `rejected`) |
| `buffer_used_bytes`, `buffer_capacity_bytes` | gauge | |
| `groups_buffered` | gauge | `class`, `state` (`open`, `ready`, `exporting`) |
| `bucket_tokens_bytes` | gauge | `class` (+ `total`) |
| `decision_cache_entries` | gauge | |
| `mode` | gauge | 0 normal, 1 shedding, 2 failure |
| `ruleset_version` | gauge | |
| `ruleset_apply_errors` | counter | |
| `export_attempts` | counter | `class`, `result` (`ok`, `retry`, `permanent`) |
| `group_wait_seconds` | histogram | `class` — от открытия до передачи |

Вместе с ними используются штатные `otelcol_receiver_refused_*`, `otelcol_exporter_enqueue_failed_*`,
`otelcol_exporter_send_failed_*`, `otelcol_exporter_queue_size/capacity`, `otelcol_process_memory_rss`,
`otelcol_process_cpu_seconds` (НИР, 3.5). Счётчики неудачных попыток не суммируются как уникальные потери.

## 8. Журнал решений (стенд)

При `decision_log.enabled=true` каждое событие пишется в JSONL асинхронно (очередь 64k; переполнение —
метрика `decision_log_dropped` и недействительность прогона):

```json
{"ts":"…","instance":"gw-0","rules_version":7,"key":"<trace_id>","event":"evicted","class":"P3","by_class":"P1","bytes":4096}
```

События: `admitted`, `reclassified`, `ready`, `exported`, `evicted`, `rejected`, `dropped`, `late`. Журнал служит
«журналом известных переходов» для проверки счётчиков ФТ-09 и разбора отдельных TraceID; в метки метрик
TraceID не попадает.

## 9. Параллелизм

- `Consume*` вызываются конкурентно приёмниками. Разбиение, подсчёт размера и классификация — вне блокировки.
- Состояние `Store` защищено одним `sync.Mutex`; время удержания — O(log n) на часть плюс вытеснение.
- Сетевые и внешние вызовы (`next.Consume*`, клиент консоли, журнал решений) — только вне блокировки.
- Таймер окна и диспетчер — отдельные горутины, завершаются по `Shutdown`.
- Часы — интерфейс `clock.Clock` (тесты на фейковых часах без `time.Sleep`).
