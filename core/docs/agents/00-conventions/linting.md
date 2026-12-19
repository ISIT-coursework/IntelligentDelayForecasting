# Линтеры

Линтеры — часть контракта кода: замечание линтера блокирует слияние так же, как упавший тест.
Отключать правило комментарием `//nolint` можно только с указанием линтера и причины
(`//nolint:gosec // путь задаёт администратор через CLI`); `//nolint` без причины — замечание ревью.

## 1. Go (`core/.golangci.yml`, golangci-lint v2)

Одна конфигурация на оба Go-модуля (`core/golang`, `core/telemetry`). Сгенерированный код (`gen/`) не проверяется.

```bash
make -C core go-lint
```

```bash
make -C core fmt
```

| Линтер | Зачем в КГП |
| --- | --- |
| `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused` | Базовый набор (`default: standard`) |
| `depguard` | Границы слоёв и модулей — §2 |
| `forbidigo` | Запрещённые вызовы — §3 |
| `exhaustive` | `switch` по enum перечисляет ВСЕ значения: машины состояний операции ТМС, версии регламента, ситуации. `default` не считается заменой |
| `sloglint` | Только `slog` с контекстом (`InfoContext(ctx, …)`), без глобального логгера: иначе теряются `trace_id` и `span_id` ([tracing.md](../04-infrastructure/tracing.md) §8) |
| `errorlint` | `errors.Is/As` вместо `==` и приведения — ошибки `apperr` оборачиваются |
| `nilerr` | Нельзя вернуть `nil`, проверив ненулевую ошибку |
| `noctx` | HTTP-запросы и SQL только с `context` (дедлайны, отмена, трассировка) |
| `bodyclose` | Закрытие тел ответов клиентов ТМС, ML, RAG |
| `rowserrcheck`, `sqlclosecheck` | `rows.Err()` и закрытие `rows` в адаптерах PostgreSQL |
| `gosec` | Базовая безопасность (в тестах отключён) |
| `testifylint` | Корректный `require`/`assert` |
| `unconvert`, `usestdlibvars` | Чистота кода |
| Форматтеры `gofumpt`, `goimports` | Единый формат; локальные импорты `github.com/ISIT-coursework/IntelligentDelayForecasting` отдельной группой |

## 2. Границы слоёв и модулей (`depguard`)

| Правило | Файлы | Ограничение |
| --- | --- | --- |
| `domain` | `internal/modules/*/domain/**` | Только стандартная библиотека и `platform/{apperr,xid,civil}` (строгий список) |
| `app` | `internal/modules/*/app/**` | Нельзя: `gen` (proto), `pgx`, `franz-go`, `net/http` |
| `advisory-no-tms` | `internal/modules/advisory/**` | Нельзя: модуль `decision` (IM-07) |
| `platform` | `internal/platform/**` | Нельзя: `internal/modules` |
| `core-no-telemetry` / `telemetry-no-core` | модули `core/golang` и `core/telemetry` | Не импортируют друг друга (D-25) |
| `telemetry-rules` | `core/telemetry/rules/**` | Нельзя: `processor`, `console` |
| `telemetry-console` | `core/telemetry/console/**` | Нельзя: `processor` |

Правило «из чужого модуля — только `<m>/facade`» depguard выразить не может: его проверяет
`internal/bootstrap/architecture_test.go` ([layering.md](layering.md)).

## 3. Запрещённые вызовы (`forbidigo`)

| Вызов | Вместо | Где разрешён |
| --- | --- | --- |
| `time.Now` | `clock.Clock` | `internal/platform/clock/` |
| `uuid.New*`, `uuid.Must` | `xid.Generator` | `internal/platform/xid/` |
| `fmt.Print*`, `print`, `println` | `slog` | `cmd/` |
| `log.Print*/Fatal*/Panic*` | `slog` | — |
| `os.Exit` | возврат ошибки в `main` | `cmd/` |

## 4. Контракты (buf)

| Проверка | Команда | Что ловит |
| --- | --- | --- |
| Линт STANDARD + формат | `make -C core proto-lint` | Имена, пакеты, уникальные Request/Response, форматирование |
| Актуальность генерации | `make -C core proto-check` | proto изменили, а `gen/` не перегенерировали |
| Обратная совместимость | `make -C core proto-breaking` | Удаление и смена типа полей, переименование RPC относительно `main` (FILE); пропускается, пока в `main` нет контрактов |

Правило «у каждого RPC есть `(idf.access.v1.access)`» проверяет тест реестра доступа, а не линтер
([api-gateway.md](../02-contracts/api-gateway.md)).

## 5. Фронтенд (ESLint, Prettier, TypeScript)

Обязательные скрипты `package.json` и состав проверок — [ci.md](ci.md#4-требования-к-фронтенд-приложению).

Одна конфигурация на весь workspace `core/typescript` (`eslint.config.js`, `prettier.config.js`).

| Инструмент | Конфигурация |
| --- | --- |
| ESLint (flat config) | `typescript-eslint` `recommendedTypeChecked`, `eslint-plugin-react-hooks`, `eslint-plugin-jsx-a11y` (U-08); запрет `console` (кроме `warn`/`error`) |
| ESLint: границы | `import-x/no-restricted-paths` — компоненты `ui` не вызывают клиент API; `libs/*` не импортируют `apps/*` |
| ESLint: безопасность | `no-restricted-syntax` — запрет `dangerouslySetInnerHTML` и `eval`; тексты LLM и регламентов выводятся как текст ([07-frontend](../07-frontend/README.md), правило 5) |
| ESLint: исчерпывающие switch | `@typescript-eslint/switch-exhaustiveness-check` — каждое значение enum из API обработано (аналог `exhaustive` в Go) |
| Prettier | `prettier --check .`; конфигурация по умолчанию + `printWidth: 100` |
| TypeScript | `strict: true`, `noUncheckedIndexedAccess: true`, `verbatimModuleSyntax: true`; проверка `tsc --noEmit` |
| steiger | Слои и public API Feature-Sliced Design (`yarn fsd:lint`), рекомендованный набор правил без baseline |

Клиент API генерируется из OpenAPI (`idf.swagger.json`) в `libs/api/src/gen`, линтером и
Prettier не проверяется; его актуальность проверяет `yarn api:check`.

## 6. Версии инструментов

Версии закреплены в Go-модулях `core/tools/proto` (buf, protoc-gen-*) и `core/tools/lint` (golangci-lint) —
отдельно, чтобы зависимости линтера не меняли версии генераторов. Установка — `make -C core tools` в `core/.bin`;
цели Makefile используют их раньше системных. Обновление версии — `go get -tool <путь>@<версия>` в нужном модуле,
затем `make -C core proto-generate` и коммит сгенерированного кода.
