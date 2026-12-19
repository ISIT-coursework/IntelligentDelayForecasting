# Модуль identity

**Назначение:** учётные записи, участки, сеансы, API-ключи интеграций, аутентификация (FR-15, IM-04).
**Контракт:** `idf/identity/v1`. **Таблицы:** `identity_*`.

## Модель

| Сущность | Поля | Инварианты |
| --- | --- | --- |
| `User` (агрегат) | id, login (уник., lower-case, `^[a-z0-9._-]{3,50}$`), display_name, role ∈ {dispatcher, analyst}, password_hash (argon2id PHC), time_zone (IANA), disabled_at, desk_ids | Диспетчер имеет ≥ 1 участок; у аналитика участков нет; роль после создания не меняется |
| `Desk` | id, code (уник.), name | code `^[A-Z0-9_-]{1,50}$` |
| `Session` | id, user_id, token_sha256 (уник.), created_at, last_seen_at, expires_at, revoked_at, user_agent, ip | Активен ⇔ `revoked_at IS NULL ∧ now < expires_at ∧ now − last_seen_at < session_idle_timeout` |
| `IntegrationClient` | id, name, role ∈ {tms_integration, telematics_integration}, key_prefix (первые 8 символов), key_sha256 (уник.), created_at, revoked_at, last_used_at | Ключ формата `idfk_<43 символа base64url>` (32 случайных байта) |

Пароль: длина ≥ `identity.password_min_length`, argon2id (m=64 МиБ, t=3, p=2, salt 16 байт, key 32 байта).
Токен сеанса: 32 случайных байта, base64url без `=`, префикс `idfs_`. Хранится только SHA-256.

## Use cases

### Login (public)

1. Нормализовать login (trim, lower).
2. Лимит попыток: ключ = SHA-256(login + IP), фиксированные окна `identity.login_rate_limit.window` в таблице
   `identity_login_throttle` (`INSERT … ON CONFLICT DO UPDATE SET attempts = attempts + 1 RETURNING attempts`,
   отдельная короткая транзакция) — общий для всех экземпляров `api`. Превышение → `too_many_attempts` (429).
   Успешный вход счётчик не сбрасывает. Окна старше суток удаляет `session_cleanup`.
3. Найти пользователя; нет → выполнить фиктивную проверку argon2id (выравнивание времени) → `invalid_credentials`.
4. Пароль не совпал → `invalid_credentials`. `disabled_at` задан → `user_disabled`.
5. Создать `Session` (expires_at = now + `session_ttl`), аудит `identity.login`.
6. Вернуть `access_token`, `expires_at`, `User` (с участками).

### Logout
Установить `revoked_at` текущему сеансу (из Principal.SessionID). Аудит `identity.logout`.

### GetCurrentUser
Вернуть пользователя Principal с участками.

### Authenticate (порт для grpcserver, не RPC)

```go
type Authenticator interface {
    Authenticate(ctx context.Context, bearer string) (authctx.Principal, error) // KindUnauthenticated при любой неудаче
}
```

- `idfk_` → ключ интеграции: `key_sha256` найден, `revoked_at IS NULL` → Principal{Kind: IntegrationClient, Role}.
  `last_used_at` обновляется не чаще 1 раза в минуту.
- `idfs_` → сеанс: активен, пользователь не заблокирован → Principal{Kind: User, Role, DeskIDs, SessionID};
  `last_seen_at` обновляется не чаще 1 раза в минуту.
- Кеш результата в памяти — только при `identity.auth_cache_ttl > 0` (по умолчанию 0): ключ — SHA-256 токена,
  инвалидация при Logout/disable только локальная, на других экземплярах отзыв действует через ≤ TTL.

### Администрирование (только CLI, см. runtime.md)

`CreateDesk`, `CreateUser`, `SetPassword`, `DisableUser` (+ отзыв всех сеансов), `CreateApiKey`,
`RevokeApiKey`. Каждое действие пишет аудит с actor = `system:cli`.

## Фоновые задачи

`session_cleanup` (раз в час): удалить сеансы с `expires_at < now − 7 дней`.

## Тесты (обязательные)

Неверный пароль и неизвестный логин дают одинаковый код; заблокированный пользователь не входит и его
токены перестают работать; истёкший/idle-сеанс → 401; ключ интеграции не проходит на пользовательские RPC
(403 по роли); лимит попыток → 429.
