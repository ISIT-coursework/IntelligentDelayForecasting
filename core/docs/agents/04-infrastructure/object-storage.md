# Хранилище файлов (S3 / SeaweedFS)

| Параметр | Значение |
| --- | --- |
| Бакет | `s3.bucket_regulations` (по умолчанию `idf-regulations`), приватный |
| Ключ объекта | `regulations/{document_id}/{version_id}/{sha256}.{ext}` (`ext`: pdf, docx, xml, md) |
| Метаданные объекта | `Content-Type` = media_type; `x-amz-meta-sha256`, `x-amz-meta-document-id`, `x-amz-meta-version-id` |
| Неизменяемость | Объект версии не перезаписывается и не удаляется (кроме сирот `object_gc`) |
| Модели ML | Бакет `idf-models` — зона ответственности training/prediction; core его не использует |

## Порт (regulation `app/ports.go`)

```go
type FileStore interface {
    Put(ctx context.Context, key string, r io.Reader, size int64, contentType string, meta map[string]string) error
    Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) // KindNotFound / KindUnavailable
    Delete(ctx context.Context, key string) error                           // только object_gc
    ListOlderThan(ctx context.Context, prefix string, before time.Time) ([]ObjectInfo, error)
}
```

## Правила

- Загрузка выполняется до транзакции, скачивание — потоково (без чтения целиком в память сверх 10 МиБ лимита).
- Проверка: после `Put` сравнить ETag/размер; при расхождении → `dependency_unavailable`.
- Бакеты создаются при развёртывании (`deploy`), core проверяет их наличие на старте.
- Ключи доступа — только env (`IDF_S3__ACCESS_KEY`, `IDF_S3__SECRET_KEY`).
- Indexing получает доступ на чтение того же бакета (отдельный ключ).
