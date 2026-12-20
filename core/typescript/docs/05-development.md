# 5. Разработка

## Установка

Нужны **Node.js 26** (версия в `.nvmrc`) и любой `yarn`. В репозитории закоммичен бинарь Yarn 4
(`.yarn/releases`), поэтому глобальный `yarn` 1.x сам передаёт ему управление; corepack не нужен.

```bash
cd core/typescript
```

```bash
yarn install
```

## Запуск

| Команда | Что происходит |
| --- | --- |
| `yarn dev:mock` | Приложение на `http://localhost:3000` без бэкенда: API отвечает демо-набор в браузере. Вход — любым паролем под логином, начинающимся с `dispatcher` или `analyst` |
| `yarn dev` | Приложение на `http://localhost:3000`, запросы `/v1` проксируются на `core` (`http://localhost:8080`, переопределяется `IDF_DEV_API_TARGET`) |

Пользователей для `yarn dev` создаёт CLI бэкенда (`core admin`), демо-рейсы — `core import demo`.

## Проверки

Те же команды выполняет CI. Перед push:

```bash
yarn lint && yarn typecheck && yarn test && yarn fsd:lint && yarn api:check
```

| Команда | Проверяет |
| --- | --- |
| `yarn lint` | ESLint (правила TypeScript, хуков React, доступности) и формат Prettier |
| `yarn typecheck` | Ошибки типов во всех пакетах |
| `yarn test` | Юнит-тесты: компоненты, сторы, форматы; API подменяется MSW, сеть не нужна |
| `yarn fsd:lint` | Границы слоёв Feature-Sliced Design |
| `yarn api:check` | Клиент API совпадает с текущим Swagger |

После изменения proto:

```bash
make -C core proto-generate
```

```bash
yarn api:generate
```

## CI

Задача `frontend` в [`.github/workflows/ci.yml`](../../../.github/workflows/ci.yml) выполняет проверки выше в
`core/typescript`; задача `build` собирает образ `web` после успешных проверок бэкенда и фронтенда. Описание —
[agents/00-conventions/ci.md](../../docs/agents/00-conventions/ci.md).

## Сборка и образ

```bash
yarn build
```

`apps/web/dist` — статика для nginx. Образ `web` собирается из каталога `core/typescript`:

```bash
docker build -f core/typescript/apps/web/Dockerfile core/typescript
```


## Куда класть код

| Что | Куда |
| --- | --- |
| Новый экран | `apps/web/src/pages/<имя>` + маршрут в `app/router` |
| Действие пользователя (форма, кнопка с запросом) | `features/<действие>` |
| Отображение предметного объекта (бейдж, строка) | `entities/<объект>` |
| Текст статуса или ошибки | `shared/config/texts` |
| Форматирование времени, чисел | `shared/lib` |

Подробные правила — [agents/07-frontend/architecture.md](../../docs/agents/07-frontend/architecture.md).

## Демо и приёмка

Вход в режиме `yarn dev:mock` доступен под именами `dispatcher` и `analyst` с любым
непустым паролем. Изменения демо-данных живут до перезагрузки вкладки.
Для запуска в браузере см. [проверки Playwright](07-acceptance.md).
`yarn api:check` создаёт файлы в памяти и сравнивает содержимое и перечень файлов.
Команда не меняет рабочее дерево и обнаруживает расхождения до добавления файлов в Git.
