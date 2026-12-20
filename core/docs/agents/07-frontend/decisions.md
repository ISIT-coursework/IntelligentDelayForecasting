# Решения фронтенда (ADR F-xx)

Каждое решение обязательно. Изменение — отдельный PR с обновлением записи (статус `Superseded by F-xx`).
Сквозные решения проекта — [01-system/decisions.md](../01-system/decisions.md) (D-xx); там же D-30
ссылается на этот документ.

Референс — фронтенд платформы Vectura (`panama/core/typescript`, приложение `frontend-v3`): стек взят
оттуда, без лишних библиотек (§3).

## 1. Решения

| ID | Решение | Причина | Следствия |
| --- | --- | --- | --- |
| F-01 | **SPA на React + TypeScript, сборка Vite**; без SSR и Node-сервера | Модель C4 `web` — браузерное приложение; бэкенд уже даёт HTTP/JSON API с Bearer-токеном; Node-сервер (BFF) добавил бы контейнер и хранилище сеансов без пользы для требований | Итог сборки — статические файлы за nginx; весь доступ к данным — через `core` API |
| F-02 | **Yarn-workspace `core/typescript`**: приложение `apps/web` и пакет клиента API `libs/api` | Сгенерированный клиент и его проверка отделены от кода экранов; как `typescript/` в референсе | Пакеты не публикуются в реестр; связь через `workspace:*` |
| F-03 | **Yarn 4 (Berry), `nodeLinker: node-modules`**, бинарь Yarn закоммичен в `.yarn/releases` (`yarnPath`) | Как в референсе; без PnP — совместимость с Vite, ESLint, IDE; `yarnPath` работает без corepack (в Node 25+ его нет в поставке) | Любой глобальный `yarn` (1.x или 4.x) передаёт управление закоммиченной версии; `yarn install --immutable` в CI |
| F-04 | **Mantine 9** — единственная библиотека компонентов (`core`, `dates`, `form`, `notifications`, `modals`, `charts`, `hooks`) | Таблицы, формы, даты, уведомления и графики из коробки; доступность по клавиатуре (U-08) | antd, MUI, Tailwind НЕЛЬЗЯ; свои компоненты — поверх Mantine в `shared/ui` |
| F-05 | **MobX 6** для состояния: сторы сеанса, страниц и действий (`makeAutoObservable`, `observer`) | Как в референсе; простая реактивность без шаблонного кода | Серверные данные живут в сторах страниц через `AsyncResource` ([architecture.md](architecture.md) §4); TanStack Query, Redux, Zustand не используются |
| F-06 | **Feature-Sliced Design** (`app → pages → widgets → features → entities → shared`), проверка `steiger` | Как в референсе; предсказуемое место для кода экранов | Правила — [architecture.md](architecture.md) §1–2; нарушение = замечание линтера |
| F-07 | **Клиент API генерируется из Swagger 2.0** (`idf.swagger.json`) утилитой `swagger-typescript-api`; сгенерированный код в git, проверка актуальности `yarn api:check` | Контракт первичен (D-04); как `gen/` в Go: изменение proto видно в diff фронтенда | Ручные типы ответов НЕЛЬЗЯ; генератор понимает Swagger 2.0 без конвертации |
| F-08 | **Аутентификация — непрозрачный токен `idfs_` в заголовке `Authorization`**, хранится в `localStorage` | D-07, cookie не используются (нет CSRF); общий сеанс во вкладках и после перезагрузки | Защита от XSS: CSP `default-src 'self'`, запрет `dangerouslySetInnerHTML`, тексты LLM — как текст ([auth-and-access.md](auth-and-access.md)) |
| F-09 | **Обновление данных — опросом** (polling) с паузой в скрытой вкладке; WebSocket и SSE нет | API — только запрос/ответ; P-06 (итог операции ≤ 30 с) выполняется опросом карточки каждые 5 с | Интервалы — [architecture.md](architecture.md) §5 |
| F-10 | **Только русский интерфейс**, тексты — в одном модуле `shared/config/texts` | ТЗ: русскоязычный интерфейс; единые термины ([glossary.md](../00-conventions/glossary.md)) | i18next и сервис переводов не подключаются; строки в JSX вне `texts` — только для подписей без доменного смысла |
| F-11 | **Тесты — Vitest + Testing Library (jsdom) + MSW**; e2e в браузере — Playwright, позже | Vitest использует конфиг Vite; MSW подменяет API по сгенерированным типам | Jest не используется; правила — [testing.md](testing.md) |
| F-12 | **Время отображается в часовом поясе пользователя** (`User.time_zone`), местное время точки — с подписью зоны; библиотека `dayjs` (`utc`, `timezone`) | API отдаёт UTC (IM-05); Mantine Dates работает на dayjs | `Date.toLocaleString` без зоны НЕЛЬЗЯ ([ui-texts-and-states.md](ui-texts-and-states.md) §4) |

## 2. Выбранные библиотеки

Версии фиксируются в `yarn.lock`; обновление мажорной версии — отдельный PR.

| Назначение | Библиотека |
| --- | --- |
| Язык | TypeScript 5, `strict` |
| Сборка и dev-сервер | Vite, `@vitejs/plugin-react`, `vite-tsconfig-paths` |
| UI | React 19, `@mantine/core`, `@mantine/hooks`, `@mantine/form`, `@mantine/dates`, `@mantine/notifications`, `@mantine/modals`, `@mantine/charts` (Recharts) |
| Стили | CSS Modules, `postcss-preset-mantine`, `postcss-simple-vars` |
| Иконки | `lucide-react` |
| Состояние | `mobx`, `mobx-react-lite` |
| Маршрутизация | `react-router` 7 (режим data router: `createBrowserRouter`) |
| Даты | `dayjs` с плагинами `utc`, `timezone`, `customParseFormat`, локаль `ru` |
| Генерация клиента API | `swagger-typescript-api` (devDependency `libs/api`) |
| Тесты | `vitest`, `@testing-library/react`, `@testing-library/user-event`, `@testing-library/jest-dom`, `jsdom`, `msw` 2 |
| Линтеры | `eslint` 9 (flat config), `typescript-eslint`, `eslint-plugin-react-hooks`, `eslint-plugin-jsx-a11y`, `eslint-plugin-import-x`, `prettier` 3, `steiger` + `@feature-sliced/steiger-plugin` |

Новая зависимость вне этой таблицы — только с записью здесь в том же PR.

## 3. Что из референса не берётся и почему

| В референсе | В КГП | Почему |
| --- | --- | --- |
| antd и antd-mobile рядом с Mantine | Только Mantine | Две библиотеки компонентов — два набора стилей, тем и правил доступности |
| WebSocket-транспорт и самописный api-client | Сгенерированный HTTP-клиент | API КГП — REST/JSON из grpc-gateway |
| Типы из Go-структур (`tygo`) | Типы из Swagger | Источник истины — proto, а не Go-структуры |
| i18next + выгрузка из Tolgee | `shared/config/texts` | Один язык (F-10); ключи сервисов переводов не нужны |
| Jest + ts-jest | Vitest | Один конфиг с Vite, ESM без обходных путей |
| ESLint 8 + airbnb | ESLint 9 flat + typescript-eslint | airbnb-конфиг не поддерживает flat config |
| Handsontable, three.js, Cytoscape, Leaflet и Яндекс Карты, PDF-просмотрщик, ACE | — | Нет требований; карта позиций — возможное расширение (open-questions G-21) |
| `react-activation` (KeepAlive), оконный менеджер | — | Экраны лёгкие; состояние фильтров хранится в URL ([architecture.md](architecture.md) §3) |
| Sentry, PostHog | — | Ошибки показывают `request_id`, по нему ищется трассировка в Grafana |
| Приватный npm-реестр, `install:gitlab`, `NPM_TOKEN` | Только публичный реестр | Зависимостей из закрытых реестров нет; в CI не нужны секреты |
| `sass` | CSS Modules + PostCSS Mantine | Mantine 7+ стилизуется без Sass |
| Baseline-исключения `steiger` | Строгий режим с первого коммита | Переносить нечего, код пишется сразу по FSD |
| Ключи API в `package.json` | Нельзя | Секреты в репозитории запрещены (IM-03) |

## 4. Зависимости инструментов и приёмки

- `@playwright/test` запускает сценарии Ф8 в Chromium.
- `@testing-library/dom` требуется Testing Library, `react-is` требуется Recharts,
  `postcss` требуется пресету Mantine. Типы платформы поставляют
  `@types/node`, `@types/react` и `@types/react-dom`.
- Для MobX 6 используется совместимая ветка `mobx-react-lite` 4.
