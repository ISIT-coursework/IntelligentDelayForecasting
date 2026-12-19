# CI: пайплайн проверок и сборки

Файл: [`.github/workflows/ci.yml`](../../../../.github/workflows/ci.yml). Запускается на pull request в `main`,
push в `main` и вручную — при изменениях в `core/**` (фронтенд `core/typescript` входит сюда) или самом workflow.
Диаграммы C4 проверяет отдельный `diagrams.yml`.

> Сейчас задача `frontend` в `ci.yml` ещё описана под каталог `web/` и npm. Перевод на этот документ
> (`core/typescript`, Yarn) — этап Ф0 ([07-frontend/implementation-plan.md](../07-frontend/implementation-plan.md), G-19).

## 1. Стадии

```mermaid
flowchart LR
  subgraph s1[Этап 1 · проверки, параллельно]
    be[backend<br/>контракты → линтеры Go → юнит-тесты Go]
    fe[frontend<br/>api:check → линтеры → юнит-тесты]
  end
  subgraph s2[Этап 2 · сборка]
    b[build ×4<br/>Docker-образы]
  end
  be --> b
  fe --> b
```

Сборка начинается, только если прошли ВСЕ проверки этапа 1. Интеграционные и e2e-тесты в CI пока не входят (§6).

## 2. Шаги

Каждый шаг — одна команда, её можно выполнить локально.

| Задача | Шаг | Команда | Падает, если |
| --- | --- | --- | --- |
| backend | Инструменты закреплённых версий | `make -C core tools` | — |
| backend | Обратная совместимость контрактов (только PR) | `make -C core proto-breaking` | Ломающее изменение proto относительно `main` |
| backend | Линт и актуальность генерации | `make -C core proto-check` | Нарушение `buf lint`/формата или `gen/` не совпадает с proto |
| backend | Линтеры Go | `make -C core go-lint` | Замечание golangci-lint ([linting.md](linting.md)) |
| backend | Юнит-тесты Go | `make -C core test` | Упал тест; гонка данных (`-race`) |
| frontend | Зависимости | `yarn install --immutable` | `yarn.lock` не соответствует `package.json` |
| frontend | Актуальность клиента API | `yarn api:check` | Swagger изменился, а клиент в `libs/api/src/gen` не перегенерирован |
| frontend | Линтеры | `yarn lint && yarn typecheck && yarn fsd:lint` | ESLint, Prettier, ошибки типов, границы слоёв FSD |
| frontend | Юнит-тесты | `yarn test` | Упал тест |
| build | Сборка образа | `docker build -f <Dockerfile> <context>` | Образ не собрался |

Матрица `frontend` — `core/typescript` (веб-приложение диспетчера и аналитика) и `core/telemetry/console/web`
(SPA консоли телеметрии — необязательный компонент ВКР, [control-plane.md](../06-telemetry-module/control-plane.md) §4).
Матрица `build` — `core`, `otelcol-idf`, `telemetry-console`, `web`. Пока каталога приложения или Dockerfile нет,
его шаги пропускаются с пометкой в журнале задачи — пайплайн остаётся зелёным и не требует правок, когда
приложение появится.

Образы публикуются в `ghcr.io/<владелец>/idf-<имя>` с тегами `<sha>` и `main` **только при push в `main`**; в PR
образ собирается без публикации.

## 3. Локально перед push

```bash
make -C core tools
```

```bash
make -C core lint test proto-check
```

Для фронтенда в `core/typescript`:

```bash
yarn install --immutable && yarn api:check && yarn lint && yarn typecheck && yarn fsd:lint && yarn test
```

## 4. Требования к фронтенд-приложению

Фронтенд — Yarn-workspace `core/typescript` ([07-frontend/workspace-layout.md](../07-frontend/workspace-layout.md)).
Задача CI работает без правок, если в корне workspace есть:

| Файл / скрипт | Требование |
| --- | --- |
| `.nvmrc` | Версия Node.js (LTS, сейчас `26`); `actions/setup-node` с `cache: yarn` |
| `.yarnrc.yml`, `.yarn/releases/*`, `yarn.lock` | Yarn 4 (`yarnPath`), зафиксированные зависимости (`yarn install --immutable`) |
| `yarn api:check` | Сгенерированный клиент совпадает со Swagger |
| `yarn lint` | `eslint . && prettier --check .` |
| `yarn typecheck` | `tsc --noEmit` во всех пакетах |
| `yarn fsd:lint` | `steiger` в приложениях |
| `yarn test` | `vitest run` — юнит-тесты, без сети и без бэкенда |
| `yarn build` | `vite build` всех приложений (используется в Dockerfile) |
| `apps/web/Dockerfile` | Контекст `core/typescript`; `yarn workspaces focus @idf/web` → сборка → статические файлы за непривилегированным nginx |

Юнит-тесты фронтенда: Vitest + Testing Library (jsdom), запросы к API подменяются MSW по типам, сгенерированным
из OpenAPI. Тесты проверяют поведение компонентов и состояние интерфейса (например, текст состояния операции
ТМС — U-05, причина отсутствия прогноза — U-09), а не вёрстку. Обязательные сценарии —
[07-frontend/testing.md](../07-frontend/testing.md).

Изменения `ci.yml` при переходе (Ф0): фильтр путей без `web/**`; в матрице `frontend` элемент `web` заменяется на
`core/typescript` с шагами Yarn (`cache: yarn`, `cache-dependency-path: core/typescript/yarn.lock`); в матрице `build`
образ `web` — контекст `core/typescript`, файл `core/typescript/apps/web/Dockerfile`. Элемент консоли телеметрии
не меняется.

## 5. Требования к Dockerfile Go-сервисов

| Образ | Контекст | Требования |
| --- | --- | --- |
| `core` | `core/golang` | Многостадийная сборка `golang:1.26` → `gcr.io/distroless/static-debian12:nonroot`; `CGO_ENABLED=0`; `ARG VERSION`, `ARG COMMIT` → `-ldflags "-X …/platform/buildinfo.Version=$VERSION -X …Commit=$COMMIT"` (S-01); точка входа `core`, роль задаётся командой (`serve --role api`) |
| `otelcol-idf` | `core/telemetry` | Сборка ocb по `builder-config.yaml` (версия ocb = версии ядра Collector в манифесте), итоговый образ distroless |
| `telemetry-console` | `core/telemetry` | Как `core`; SPA консоли собирается отдельной стадией Node и встраивается (`embed`) |

Контекст сборки — каталог модуля: сгенерированный код лежит в git, `core/contracts` внутри образа не нужен.

## 6. Что пока не входит в CI

| Проверка | Когда добавляется | Как |
| --- | --- | --- |
| Интеграционные тесты (`-tags integration`, testcontainers) | С первыми адаптерами PostgreSQL (этап 1.3 плана) | Шаг `make -C core test-integration` в задаче `backend` (Docker на раннере есть) |
| e2e-наборы S-02 | После этапа 6 (вертикальный сценарий) | Этап 3 после `build`: поднять compose из собранных образов, `make test-e2e` |
| Тесты Python-сервисов `ml-rag` | По решению команды ML/RAG | Отдельный workflow с фильтром `ml-rag/**` |

## 7. Правила

- Обязательные проверки для слияния в `main`: `backend` и все задачи `frontend`, `build`.
- Пайплайн на PR укладывается в 10 минут; дольше — повод разделить тесты или включить кеш.
- Новые проверки добавляются как цель Makefile или npm-скрипт, а в workflow — одной строкой `run:`.
- Секреты в CI не нужны: для публикации в GHCR используется `GITHUB_TOKEN` с правом `packages: write` только у задачи `build`.
