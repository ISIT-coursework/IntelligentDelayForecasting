# Модуль regulation

**Назначение:** регламенты получателей: документы, версии, оригиналы в S3, индексация, публикация, снятие,
проблемы. **Контракты:** `idf/regulation/v1`, `idf/events/v1/regulation_events.proto`.
**Требования:** FR-06, FR-07 (разрешённые версии), R-10, IF-08, P-09, PH-08, IM-06.

## Модель

### Агрегат `Document`
`id, title, recipient_id, document_type, scope_description, created_by, created_at, updated_at`.
Изменение полей документа после создания в v1 не поддерживается.

### Агрегат `DocumentVersion`

| Поле | Правило |
| --- | --- |
| id, document_id, number | number = max+1 в документе (под блокировкой документа) |
| label | Уникален в документе |
| status | Машина состояний ниже |
| effective_from, effective_to | `civil.Date`; to пусто = бессрочно; `to ≥ from` |
| file | name, format, media_type, size_bytes, sha256, object_key |
| index | job_id, attempt, chunk_count, page_count, index_name, requested_at, completed_at, error_code, error_message |
| uploaded_by/at, published_by/at, closed_by/at, close_reason, notes, version (optimistic) | |

### Машина состояний

| Из \ команда | RequestIndex (авто/Retry) | IndexSucceeded | IndexFailed | Publish | Reject | Withdraw |
| --- | --- | --- | --- | --- | --- | --- |
| UPLOADED | → INDEXING | — | — | ✗ | ✗ | ✗ |
| INDEXING | ✗ | → INDEXED | → INDEX_FAILED | ✗ | ✗ | ✗ |
| INDEX_FAILED | → INDEXING (attempt+1 ≤ max) | ✗ | ✗ | ✗ | → REJECTED | ✗ |
| INDEXED | ✗ | ✗ | ✗ | → PUBLISHED | → REJECTED | ✗ |
| PUBLISHED | ✗ | ✗ | ✗ | ✗ | ✗ | → WITHDRAWN |
| REJECTED, WITHDRAWN | ✗ | ✗ | ✗ | ✗ | ✗ | ✗ |

✗ → `version_invalid_state` (metadata.current_status). Результат индексации для версии не в INDEXING или
с чужим `job_id/attempt` игнорируется (поздний/повторный результат).

`INDEX_FAILED → Reject` разрешён, чтобы аналитик мог закрыть безнадёжную версию.

### Правило периодов действия (инвариант публикации)

PUBLISHED-версии одного документа имеют **непересекающиеся** периоды. При `Publish(V)`:

1. Найти PUBLISHED-версии документа, пересекающиеся с `[V.from, V.to]`.
2. Если пересекается ровно одна версия P, у которой `P.to` пусто и `P.from < V.from` → автоматически
   установить `P.to = V.from − 1 день` (вернуть в `closed_previous`, событие `RegulationVersionPublished.closed_version_*`).
3. Любое иное пересечение → `effective_period_overlap` (metadata.conflicting_version_id). Аналитик должен снять
   (Withdraw) конфликтующую версию или загрузить версию с другим периодом.

### Разрешённые версии (фасад `ListAllowedVersions(recipientID, asOf)`)

```sql
SELECT v.* FROM regulation_versions v JOIN regulation_documents d ON d.id = v.document_id
WHERE d.recipient_id = $1 AND v.status = 'published'
  AND v.effective_from <= $2 AND (v.effective_to IS NULL OR v.effective_to >= $2)
```

Снятые, неопубликованные и чужие версии никогда не возвращаются (FR-07, IM-06).

### `RegulationIssue`
`id, kind, status, recipient_id, version_ids[] (отсортированы), dedup_key, detected_in_recommendation_id,
description, detected_at, resolved_by/at, resolution`.
`dedup_key = kind + recipient_id + join(version_ids)`; `UNIQUE (dedup_key) WHERE status='open'` —
повторное обнаружение того же конфликта не создаёт вторую открытую проблему.

## Use cases

### CreateDocument
Получатель существует (`trip/facade.GetRecipient`) → иначе `recipient_not_found`. Аудит.

### UploadVersion (P-09, PH-08)

1. Документ существует.
2. Проверки содержимого: `format ∈ allowed_formats` (`unsupported_format`); размер ≤ `max_file_bytes`
   (PGV уже ограничил); сигнатура (`file_signature_mismatch`): PDF начинается с `%PDF-`; DOCX — ZIP с
   `[Content_Types].xml` и `word/document.xml`; XML — `encoding/xml` с `Strict`, DTD/ENTITY запрещены;
   Markdown — валидный UTF-8. `effective_to ≥ effective_from` (`effective_period_invalid`).
3. Вычислить SHA-256; ключ объекта `regulations/{document_id}/{version_id}/{sha256}.{ext}`.
4. Загрузить в S3 (**до** транзакции; при ошибке → `dependency_unavailable`). Повторная загрузка того же
   ключа безопасна.
5. Транзакция: блокировка документа, проверка `label` (`version_label_taken`), number = max+1, версия
   `UPLOADED` → сразу `RequestIndex`: создать `regulation_index_jobs(job_id, attempt=1)`, статус `INDEXING`,
   outbox `RegulationIndexRequested`. Аудит.
6. Если транзакция упала после загрузки в S3 — объект остаётся сиротой; задача `object_gc` (раз в сутки)
   удаляет объекты без версии старше 24 ч.

Проверка текстового слоя PDF — ответственность indexing (`no_text_layer`), т. к. требует разбора документа.

### OnIndexCompleted (consumer `core.regulation.index-results`)

Inbox → версия `FOR UPDATE` → проверить `job_id/attempt` текущего задания и статус INDEXING, иначе игнор.
`sha256` результата ≠ версии → INDEX_FAILED(`checksum_mismatch`).
SUCCEEDED → INDEXED (chunk_count, page_count, index_name). FAILED_* → INDEX_FAILED (error_code/message).
Для `FAILED_TRANSIENT` и `attempt < max_index_attempts` → автоматически `RequestIndex` (attempt+1).
Аудит. Опубликованные версии этого документа не затрагиваются (R-10).

### Фоновая `index_watchdog` (каждую минуту)
INDEXING с `requested_at < now − index_timeout` → INDEX_FAILED(`index_timeout`).

### PublishVersion
Аналитик. Транзакция: блокировка документа и всех его PUBLISHED-версий → правило периодов → PUBLISHED →
outbox `RegulationVersionPublished` → аудит.

### RejectVersion / WithdrawVersion
Переход по таблице, `close_reason` обязателен. Withdraw → outbox `RegulationVersionWithdrawn`. Аудит.
Ранее сохранённые рекомендации и решения сохраняют ссылки на версию (данные не удаляются).

### RetryIndexing
INDEX_FAILED или UPLOADED; `attempt + 1 > max_index_attempts` → `index_attempts_exhausted`.

### ReportIssue (фасад, вызывается advisory в его транзакции)
Upsert открытой проблемы по `dedup_key`. Возвращает id.

### ListIssues / ResolveIssue
Только аналитик. Resolve: OPEN → RESOLVED, `resolution` обязателен; повтор → `issue_already_resolved`.

### Чтение для диспетчера
`ListVersions`/`GetVersion`/`DownloadVersionFile` для роли DISPATCHER: только PUBLISHED, иначе
`regulation_version_not_found`; фильтр статусов игнорируется. `DownloadVersionFile` стримит объект из S3:
`HttpBody{content_type: media_type, data}` + заголовок `Content-Disposition: attachment; filename*=UTF-8''<name>`.

## Тесты (обязательные)

Полная таблица переходов (разрешённые и запрещённые); правило периодов (авто-закрытие, конфликт); поздний
результат индексации игнорируется; сбой индексации новой версии не меняет опубликованную (R-10); диспетчер
не видит INDEXED; подмена сигнатуры файла; XML с внешней сущностью отклоняется; повтор события результата.

В ответах о проблемах регламентов `RegulationIssue.document_by_version` сопоставляет каждому идентификатору версии из `version_ids` идентификатор её документа для перехода к версии.
