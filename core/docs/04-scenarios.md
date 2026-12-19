# 4. Ключевые сценарии

Диаграммы упрощены: проверки доступа, логирование и аудит выполняются в каждом шаге, но не показаны.
Подробные алгоритмы — в [agents/03-domain](agents/03-domain/).

## 4.1. Импорт рейса из ТМС

```mermaid
sequenceDiagram
  participant TMS as ТМС
  participant API as core API
  participant Trip as trip
  participant DB as PostgreSQL
  participant K as Kafka
  TMS->>API: POST /v1/integrations/tms/trip-plans (пачка планов)
  API->>Trip: IngestTripPlans
  loop каждый план
    Trip->>DB: дедупликация по (source, event_id), проверка ревизии
    Trip->>DB: рейс, посещения, новая версия плана + outbox TripPlanAccepted
  end
  API-->>TMS: результат по каждому элементу: CREATED / UPDATED / DUPLICATE / STALE / INVALID
  DB-->>K: ретранслятор outbox публикует события
```

Повтор того же сообщения возвращает `DUPLICATE` и ничего не меняет. Устаревшая ревизия — `STALE`.
Координаты телематики принимаются так же, пачкой, и обновляют актуальность данных рейса.

## 4.2. Прогноз задержки

```mermaid
sequenceDiagram
  participant Trip as trip
  participant F as forecast
  participant K as Kafka
  participant B as мост прогноза (в core)
  participant ML as ML-сервис
  participant M as monitoring
  Trip->>K: TripSnapshotCreated (снимок по расписанию, по событию или вручную)
  K->>F: OnSnapshotCreated
  F->>K: VisitPredictionRequested по каждому ожидаемому посещению (признаки visit-features/v1)
  K->>B: запрос
  B->>ML: POST /v1/predict
  ML-->>B: delay_probability, model_version
  B->>K: VisitPredictionProduced
  K->>F: AcceptPredictionResult — проверка версии модели, диапазона [0;1], актуальности снимка
  F->>K: VisitPredictionAccepted (или VisitPredictionUnavailable)
  K->>M: пересчёт ситуации посещения
```

Если ML не ответил вовремя, запрос истекает, посещение получает статус «прогноз недоступен» с причиной,
а ситуация — соответствующую причину приоритета. Порог риска (по умолчанию 0,53) задаётся в конфигурации.

## 4.3. Очередь и карточка ситуации

Диспетчер запрашивает `GET /v1/situations` с фильтрами по приоритету, состоянию и получателю — видит только
свои участки. Карточка (`GET /v1/situations/{situation_id}`) собирает за один запрос: рейс и посещение, актуальность
данных, прогноз, причины приоритета, последнюю рекомендацию, решения и операции.

## 4.4. Рекомендация по регламентам

```mermaid
sequenceDiagram
  actor D as Диспетчер
  participant A as advisory
  participant R as regulation
  participant RAG as RAG-сервис
  D->>A: CreateRecommendation(situation_id)
  A->>A: контекст: ситуация, посещение, получатель, прогноз
  A->>R: разрешённые версии регламентов получателя на дату приёмки
  A->>RAG: POST /v1/answer (вопрос + минимальный контекст, без персональных данных)
  RAG-->>A: ответ, ссылки на фрагменты
  A->>A: отбросить ссылки вне разрешённых версий
  A-->>D: рекомендация: статус, текст, действия, ссылки на версии
```

Если подтверждённых ссылок нет — статус «недостаточно контекста». Если RAG недоступен — «сервис недоступен»,
и диспетчер работает без рекомендации.

## 4.5. Решение и операция в ТМС (с неизвестным исходом)

```mermaid
sequenceDiagram
  actor D as Диспетчер
  participant Dec as decision
  participant DB as PostgreSQL
  participant W as отправщик (фон)
  participant TMS as ТМС
  D->>Dec: RecordDecision(idempotency_key, plan_version, перенос приёмки)
  Dec->>DB: решение + операция PREPARED + событие — одна транзакция
  Dec-->>D: решение принято, операция PREPARED
  W->>DB: PREPARED → SENDING (фиксируется ДО вызова)
  W->>TMS: POST /v1/reception-reschedule-requests (Idempotency-Key, request_id)
  TMS--xW: тайм-аут
  W->>DB: SENDING → UNKNOWN
  Note over W,TMS: сверка, повторная отправка запрещена
  W->>TMS: GET /v1/operations/by-request/{request_id}
  alt найдено
    TMS-->>W: accepted / confirmed + слот
    W->>DB: состояние по ответу ТМС
  else 404 — запрос не дошёл
    W->>DB: UNKNOWN → PREPARED, затем повторная отправка с тем же ключом
  end
```

Повторное нажатие кнопки диспетчером с тем же `idempotency_key` возвращает то же решение. Изменение плана
проверяется по версии плана: если план успел измениться — конфликт, решение нужно принять заново.
Подтверждённый слот приёмки попадает в рейс только из подтверждения ТМС.

## 4.6. Регламент: от загрузки до публикации

```mermaid
sequenceDiagram
  actor An as Аналитик
  participant Reg as regulation
  participant S3 as SeaweedFS
  participant K as Kafka
  participant Idx as индексация
  An->>Reg: UploadVersion(файл, период действия)
  Reg->>S3: оригинал (ключ по SHA-256)
  Reg->>K: RegulationIndexRequested (версия INDEXING)
  K->>Idx: индексация в Qdrant
  Idx->>K: RegulationIndexCompleted (успех / ошибка)
  K->>Reg: INDEXED или INDEX_FAILED
  An->>Reg: PublishVersion — проверка непересечения периодов
  Reg->>K: RegulationVersionPublished
```

Сбой индексации новой версии не влияет на уже опубликованные. Снятая версия перестаёт использоваться в
рекомендациях, но остаётся доступной для исторических решений.

## 4.7. Аналитика

PeerDB непрерывно реплицирует нужные таблицы PostgreSQL в ClickHouse. Модуль analytics читает только
представления ClickHouse и в каждом ответе указывает `data_as_of` — момент, на который актуальна реплика.
Недоступность ClickHouse не мешает оперативной работе диспетчера.
