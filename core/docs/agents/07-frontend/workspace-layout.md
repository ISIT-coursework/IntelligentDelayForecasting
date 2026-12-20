# Структура `core/typescript`

Отмечено: **[есть]** — уже создано; **[создать]** — создаётся при реализации; **[ген]** — генерируется,
руками не правится.

## 1. Дерево

```
core/typescript/                               [есть]   корень Yarn-workspace (F-02)
├── package.json                               [создать] private, workspaces, packageManager, общие скрипты (§2)
├── .yarnrc.yml                                [создать] nodeLinker: node-modules, yarnPath, enableTelemetry: false
├── .yarn/releases/yarn-4.*.cjs                [создать] закоммиченный бинарь Yarn (F-03)
├── yarn.lock                                  [создать]
├── .nvmrc                                     [создать] версия Node.js (26)
├── tsconfig.base.json                         [создать] общие опции компилятора (§3)
├── eslint.config.js                           [создать] flat config для всех пакетов (linting.md §5)
├── prettier.config.js, .prettierignore        [создать] printWidth 100; игнор: dist, libs/api/src/gen
├── vitest.config.ts                           [создать] test.projects: apps/*, libs/*
├── README.md                                  [есть]   обзор для людей
├── docs/                                      [есть]   документация для людей
├── apps/
│   ├── web/                                   [создать] @idf/web — приложение диспетчера и аналитика
│   │   ├── package.json                       dev, build, preview, typecheck, fsd:lint
│   │   ├── index.html
│   │   ├── public/mockServiceWorker.js        [ген]    `msw init`, используется только в `dev:mock`
│   │   ├── vite.config.ts                     порт 3000, proxy /v1 и /swagger → core (§4)
│   │   ├── vitest.config.ts                   jsdom, setupFiles: src/shared/testing/setup.ts
│   │   ├── postcss.config.cjs                 postcss-preset-mantine, postcss-simple-vars
│   │   ├── steiger.config.ts                  рекомендованный набор правил FSD, без baseline
│   │   ├── tsconfig.json                      extends ../../tsconfig.base.json, paths @/* → src/*
│   │   ├── Dockerfile                         сборка → nginx (§6)
│   │   ├── nginx.conf                         SPA fallback, CSP, кеширование
│   │   └── src/                               слои FSD (architecture.md)
│   │       ├── app/        session/, router/, layouts/, styles/, index.tsx
│   │       ├── pages/      login, situations, situation-card, trips, trip, regulations, regulation, …
│   │       ├── widgets/    app-header, situation-summary, forecast-panel, recommendation-panel, operations-panel, …
│   │       ├── features/   auth-by-login, record-decision, request-recommendation, reconcile-operation, …
│   │       ├── entities/   session, situation, trip, visit, forecast, recommendation, decision, operation, regulation, recipient
│   │       └── shared/     api/, config/ (texts, routes, env), lib/ (time, format, async-resource, polling),
│   │                       ui/ (тема Mantine, StatusBadge, ErrorAlert, EmptyState, DateTimeText, ConfirmDialog, …), testing/
└── libs/
    └── api/                                   [создать] @idf/api — клиент API и HTTP-рантайм (api-client.md)
        ├── package.json                       generate: node scripts/generate.mjs
        ├── scripts/generate.mjs               запуск swagger-typescript-api по idf.swagger.json
        └── src/
            ├── gen/                           [ген]    Api, data-contracts
            ├── http/                          createApiClient, ApiError, idempotency, files, pagination
            ├── msw/                           фабрики MSW-обработчиков на сгенерированных типах (testing.md)
            │   └── demo/                      демо-набор для `dev:mock`: ~20 ситуаций, все статусы операций, прогнозов и версий
            └── index.ts
```

Правила размещения:

- Код приложения — в его `src` по FSD. Клиент API вынесен в пакет `libs/api`, чтобы сгенерированный код и его
  проверка (`api:check`) не смешивались с кодом экранов. `libs/*` не импортируют `apps/*`.
- Сгенерированный код (`libs/api/src/gen`) лежит в git и меняется только `yarn api:generate`.

## 2. Скрипты корневого `package.json`

Каждая проверка CI — один скрипт, его можно выполнить локально из `core/typescript`.

| Скрипт | Команда | Назначение |
| --- | --- | --- |
| `dev` | `yarn workspace @idf/web dev` | Dev-сервер приложения на `http://localhost:3000` |
| `dev:mock` | `yarn workspace @idf/web dev:mock` | Dev-сервер без бэкенда: API отвечает MSW в браузере по демо-набору `@idf/api/msw/demo` (вход — любым логином: `dispatcher*` или `analyst*`) |
| `build` | `yarn workspaces foreach -At run build` | Сборка всех пакетов в порядке зависимостей |
| `lint` | `eslint . && prettier --check .` | ESLint и формат |
| `format` | `prettier --write . && eslint . --fix` | Исправить формат |
| `typecheck` | `yarn workspaces foreach -Ap run typecheck` | `tsc --noEmit` в каждом пакете |
| `test` | `vitest run` | Юнит-тесты всех пакетов, без сети и бэкенда |
| `e2e` | `yarn workspace @idf/web e2e` | Playwright с MSW после сборки |
| `test:watch` | `vitest` | Режим наблюдения |
| `fsd:lint` | `yarn workspace @idf/web fsd:lint` | `steiger ./src` в приложении |
| `api:generate` | `yarn workspace @idf/api generate` | Перегенерировать клиент из Swagger |
| `api:check` | `yarn workspace @idf/api generate --check` | Сверка с генерацией в памяти, включая новые и удалённые файлы |

## 3. TypeScript

`tsconfig.base.json` (обязательные опции):

| Опция | Значение | Зачем |
| --- | --- | --- |
| `strict` | `true` | |
| `noUncheckedIndexedAccess` | `true` | Индекс массива и словаря может вернуть `undefined` |
| `noImplicitOverride`, `noFallthroughCasesInSwitch` | `true` | |
| `verbatimModuleSyntax` | `true` | Типы импортируются через `import type` |
| `module` / `moduleResolution` | `ESNext` / `Bundler` | Под Vite |
| `target`, `lib` | `ES2022`, `["ES2022", "DOM", "DOM.Iterable"]` | |
| `jsx` | `react-jsx` | |
| `skipLibCheck` | `true` | |

В приложении: `paths: {"@/*": ["./src/*"]}`; пакет `@idf/api` подключается по имени
через `workspace:*`, без `paths`.

Исчерпывающие `switch` по enum из API обязательны: ветка `default` вызывает `assertNever(value)`, чтобы новое
значение enum в контракте давало ошибку компиляции, а не пустой текст на экране (аналог линтера `exhaustive` в Go).

## 4. Конфигурация окружения

Секретов во фронтенде нет. Переменные читаются только в `shared/config/env.ts`.

| Переменная | Где | По умолчанию | Смысл |
| --- | --- | --- | --- |
| `VITE_API_BASE_URL` | сборка | `""` (тот же origin) | Префикс API. На стенде API и SPA за одним proxy, поэтому пусто |
| `VITE_BUILD_VERSION`, `VITE_BUILD_COMMIT` | сборка (Docker `ARG`) | `dev` | Версия и коммит в подвале приложения (S-01) |
| `VITE_API_MOCKS` | dev-сервер (`dev:mock`) | `false` | Включить MSW в браузере. В production-сборке код моков не попадает в бандл (динамический импорт под условием `import.meta.env.DEV`) |
| `IDF_DEV_API_TARGET` | dev-сервер `web` | `http://localhost:8080` | Куда Vite проксирует `/v1`, `/swagger` |

Dev-сервер проксирует API, поэтому браузер видит один origin и CORS не нужен; `http.cors.allowed_origins`
core (`http://localhost:3000`) остаётся запасным вариантом для запуска без прокси.

## 5. Сборка

`yarn build` → `apps/web/dist` (`base: /`), раздаётся образом `web` (nginx) за proxy на `/`.
Имена файлов сборки содержат хеш; `index.html` не кешируется, ассеты — `Cache-Control: max-age=31536000, immutable`.

## 6. Образы

| Образ | Dockerfile | Контекст | Требования |
| --- | --- | --- | --- |
| `web` | `core/typescript/apps/web/Dockerfile` | `core/typescript` | Стадия `node:26-alpine`: копировать `package.json` пакетов, `.yarn/`, `.yarnrc.yml`, `yarn.lock` → `yarn workspaces focus @idf/web` → исходники → `yarn workspace @idf/web build` с `ARG VERSION`, `ARG COMMIT`. Итог — `nginxinc/nginx-unprivileged:alpine`, порт 8080, только `dist/` и `nginx.conf` |

`nginx.conf` для `web`:

- `try_files $uri /index.html` — маршруты SPA;
- заголовки: `Content-Security-Policy: default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'`
  (`unsafe-inline` для стилей нужен Mantine), `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`;
- `/healthz` → 200 для проверки контейнера.
