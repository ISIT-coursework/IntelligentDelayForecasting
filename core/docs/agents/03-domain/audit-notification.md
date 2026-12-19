# Модули audit и notification

## audit

**Назначение:** неизменяемый журнал значимых действий (FR-13, S-03). Пишется **в транзакции** изменения
через порт `AuditWriter` (фасад `audit/facade.Audit.Write`).

### Запись

```go
type Entry struct {
    ID            xid.ID
    Action        string   // <module>.<event>, см. перечень
    ObjectType    string   // decision | tms_operation | situation | regulation_version | trip | session | ...
    ObjectID      xid.ID
    ActorID       *xid.ID  // nil для system
    ActorKind     string   // user | integration_client | system
    ActorRole     string
    CorrelationID string   // situation_id, если известен
    At            time.Time
    Summary       string   // краткое описание на русском, без секретов и персональных данных
    Data          map[string]any // структурированные детали (без секретов)
}
```

### Обязательные действия

| Action | Модуль |
| --- | --- |
| `identity.login`, `identity.logout`, `identity.user_created`, `identity.user_disabled`, `identity.api_key_created`, `identity.api_key_revoked` | identity |
| `trip.plan_accepted` | trip |
| `regulation.document_created`, `regulation.version_uploaded`, `regulation.version_indexed`, `regulation.version_index_failed`, `regulation.version_published`, `regulation.version_rejected`, `regulation.version_withdrawn`, `regulation.issue_resolved` | regulation |
| `advisory.recommendation_created` | advisory |
| `decision.recorded`, `tms_operation.created`, `tms_operation.state_changed`, `tms_operation.reconcile_requested` | decision |

Таблица `audit_entries` — только INSERT (роль БД приложения не имеет UPDATE/DELETE на неё, см. postgres.md).
Чтение — `ListByObjects` для трассировки решения.

## notification (опционально)

**Назначение:** доставка уведомлений диспетчеру в мессенджер. Выключено по умолчанию (`notification.enabled=false`).
Не влияет на бизнес-процессы.

| Событие | Условие | Текст |
| --- | --- | --- |
| `SituationOpened` | `priority_level ≥ notification.min_priority` | «Рейс {ext_trip}, получатель {code}: {level}. {причины}» |
| `SituationPriorityChanged` | новый уровень ≥ min_priority и выше прежнего | «Приоритет повышен до {level}…» |
| `TmsOperationStateChanged` | `to ∈ {UNKNOWN, REJECTED, CONFIRMED}` | «Запрос в ТМС: {состояние текстом}» |

Чат выбирается по `desk_code` (`notification.telegram.chat_ids_by_desk`); нет чата — не отправлять.
`notification_deliveries(event_id PK, channel, chat_id, status, attempts, last_error, sent_at)` — дедупликация и
повторы (3 попытки с паузой 10 с). Текст не содержит персональных данных и координат.
