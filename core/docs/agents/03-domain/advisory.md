# Модуль advisory

**Назначение:** рекомендации по ситуациям и вопросы к регламентам через RAG с проверкой оснований.
**Контракт:** `idf/advisory/v1`. **Требования:** FR-07, FR-08, R-06, IM-06, IM-07, P-04, P-07, U-03, U-09.

**IM-07:** модуль не имеет доступа к операциям ТМС и к изменению плана/слота. Он не импортирует `decision`
и `trip` команды; только читает фасады. Проверяется depguard.

## Модель

### `Recommendation` (неизменяема)
Поля — proto `Recommendation`. Хранение: `advisory_recommendations` + `advisory_citations`
(текст фрагмента сохраняется — исторические решения показывают основание даже после снятия версии).

### `RegulationQuery` (журнал вопросов `AskRegulations`)
`id, asked_by, recipient_id, as_of, question, status, answer, citations (jsonb), rag_request_id, created_at` —
для аудита и анализа качества.

## CreateRecommendation (синхронно, P-04 ≤ 15 с)

Вход: `situation_id`, `question?`, `confirmed_expected_arrival?`.

1. `monitoring/facade.GetSituation` → нет или чужой участок → `situation_not_found`; `CLOSED` → `situation_closed`.
2. Контекст: `trip/facade.GetVisitContext(visit_id)` (план, получатель, planned_arrival с зоной, окно, слот);
   `forecast/facade.GetVisitForecast(visit_id)`.
3. `as_of` = локальная дата `planned_arrival` в зоне точки.
4. `regulation/facade.ListAllowedVersions(recipient_id, as_of)`.
   Пусто → сохранить рекомендацию `NO_SOURCES`, `missing_information = ["Нет опубликованного регламента получателя, действующего на {as_of}"]`,
   **в той же транзакции** `ReportIssue(MISSING_REGULATION)`; RAG не вызывать.
5. Вопрос: `question` или `advisory.default_question_template`.
6. `RagClient.Answer` (тайм-аут `answer_timeout`) с контекстом: recipient code, `as_of`, planned_eta (локальное
   время без смещения), shipment_date, `delay_probability` (только если availability = AVAILABLE), `expected_arrival`
   (только `confirmed_expected_arrival`). Нет прогноза → `missing_information += "Актуальный прогноз недоступен"`.
7. Ошибка Answer → `RagClient.Search` (тайм-аут `search_timeout`) → `SEARCH_ONLY` с citations из hits;
   ошибка Search → `UNAVAILABLE`, `warnings = ["Поиск по регламентам недоступен: подтверждённых оснований нет"]` (R-06).
8. **Проверка ссылок** (`FilterCitations(sources, allowed)`): источник допустим ⇔ `(document_id, version_id)` ∈ allowed.
   Недопустимые отбрасываются, `discarded_citations` += n, лог `Warn` с id версий (без текста).
   Действия (`recommendations[].citations`), все ссылки которых отброшены, удаляются.
9. Итоговый статус — таблица в [external-integrations.md](../02-contracts/external-integrations.md#rag-advisory-adaptersrag):
   `answered` + ≥ 1 допустимой ссылки → `GROUNDED`; `answered` без ссылок → `NO_SOURCES` и `answer` очищается
   (нельзя выдавать текст без оснований как рекомендацию — ТЗ 3.2.4.1).
10. Маппинг действий RAG (`Recommendation{action, condition, citations}`) в `ProposedAction`: `kind` определяется
    по ключевым словам action (`перенос|слот|окно` → RECEPTION_RESCHEDULE; `план|маршрут|порядок` → PLAN_CHANGE;
    `уведом|сообщ` → NOTIFY_RECIPIENT; иначе OTHER). Это эвристика UI; решение принимает диспетчер.
11. Транзакция: сохранить рекомендацию и ссылки; `CONFLICTING_SOURCES` → `ReportIssue(CONFLICTING_SOURCES, version_ids из ссылок)`;
    аудит `advisory.recommendation_created` (correlation = situation_id).
12. Вернуть рекомендацию (HTTP 201).

Шаги 1–7 выполняются ВНЕ транзакции. Вероятность никогда не превращается в ETA: `expected_arrival` берётся
только из подтверждённого значения.

## AskRegulations / SearchRegulations

Как шаги 3–9 без ситуации: `recipient_id` обязателен, `as_of` = запрос или сегодня (UTC).
Ответ не сохраняется как рекомендация; `AskRegulations` пишет `advisory_queries`. `SearchRegulations` —
только `Search`, результаты фильтруются по разрешённым версиям; `top_k` по умолчанию `default_top_k`.

## Чтение

`GetRecommendation`, `ListRecommendations` — доступ через `desk_id` ситуации.

## Тесты (обязательные)

Источник чужого получателя/снятой версии отбрасывается (IM-06: 0 положений других получателей); `answered` без
допустимых ссылок → `NO_SOURCES`; RAG 503 → `SEARCH_ONLY`; RAG и Search недоступны → `UNAVAILABLE` (R-06);
нет регламента → `NO_SOURCES` + issue; `conflicting_sources` → issue создаётся один раз; delay_probability не
передаётся при UNAVAILABLE прогнозе; в запрос RAG не попадают trip_id/visit_id/координаты.
