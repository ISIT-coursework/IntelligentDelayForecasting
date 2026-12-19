# Фронтенд — спецификация для агентов-исполнителей

Этот раздел — **нормативная** спецификация веб-приложения КГП для диспетчера и аналитика (`web`). Код живёт в
`core/typescript` — Yarn-workspace на TypeScript. Обзор для людей — [`core/typescript/README.md`](../../../typescript/README.md).

SPA консоли правил телеметрии — необязательный компонент модуля ВКР; его спецификация —
[06-telemetry-module/control-plane.md](../06-telemetry-module/control-plane.md) §4, этот раздел её не заменяет.

Слова **ДОЛЖЕН / НЕЛЬЗЯ / МОЖНО** — в смысле RFC 2119, как во всей спецификации [agents/](../README.md).
Если реализация расходится с документом — меняется документ (в том же PR) или реализация.

## Источники истины (по убыванию приоритета)

1. Proto-контракты и сгенерированный из них OpenAPI: `core/golang/gen/openapi/idf.swagger.json`. Фронтенд не придумывает поля, маршруты и коды —
   только читает их из спецификации.
2. Спецификации модулей бэкенда [03-domain/](../03-domain/) — смысл статусов, правил и ошибок.
   [02-contracts/api-catalog.md](../02-contracts/api-catalog.md) — роли и область доступа каждого RPC,
   [02-contracts/error-catalog.md](../02-contracts/error-catalog.md) — коды ошибок.
3. Этот раздел.
4. Требования ТЗ: удобство U-01…U-10 и производительность P-01, P-02, P-04…P-07, P-10
   (`sprint 2/sources/3.1-requirements.md`), C4-модель контейнера `web` — [`diagrams/model/web.dsl`](../../../../diagrams/model/web.dsl).

## Порядок чтения

| Шаг | Документ | Зачем |
| --- | --- | --- |
| 1 | [decisions.md](decisions.md) | Стек, принятые решения F-xx, чего в проекте нет |
| 2 | [workspace-layout.md](workspace-layout.md) | Дерево `core/typescript`, скрипты, конфигурация, сборка |
| 3 | [architecture.md](architecture.md) | Слои FSD, правила импорта, MobX-сторы, загрузка данных |
| 4 | [api-client.md](api-client.md) | Генерация клиента, правила JSON, ошибки, файлы, пагинация |
| 5 | [auth-and-access.md](auth-and-access.md) | Вход, сеанс, роли, 401/403/404 |
| 6 | [screens.md](screens.md) | Каталог экранов: маршрут → роль → RPC → состояния → требования |
| 7 | [ui-texts-and-states.md](ui-texts-and-states.md) | Тексты статусов и ошибок, форматы, доступность |
| 8 | [testing.md](testing.md) | Обязательные тесты фронтенда |
| 9 | [implementation-plan.md](implementation-plan.md) | Этапы трека Ф и критерии готовности |

Общие правила CI и линтеров — в [00-conventions/ci.md](../00-conventions/ci.md) и
[00-conventions/linting.md](../00-conventions/linting.md) (разделы о фронтенде).

## Состав

```
07-frontend/
├── README.md               этот файл
├── decisions.md            стек и ADR F-xx; что взято из референса и что нет
├── workspace-layout.md     дерево core/typescript, package.json, tsconfig, Vite, Docker
├── architecture.md         FSD, импорты, MobX, роутинг, загрузка и опрос данных
├── api-client.md           генерация из Swagger, HTTP-рантайм, ошибки, файлы, MSW
├── auth-and-access.md      сеанс, хранение токена, охрана маршрутов, роли
├── screens.md              каталог экранов
├── ui-texts-and-states.md  enum → текст, код ошибки → сообщение, форматы, U-08
├── testing.md              Vitest + Testing Library + MSW: что обязательно
└── implementation-plan.md  этапы Ф0–Ф8
```

## Золотые правила

1. **Контракт первичен.** Типы и методы API — только сгенерированные из Swagger. Ручные типы ответов API
   НЕЛЬЗЯ. Нет нужного поля — сначала proto ([02-contracts/proto-guidelines.md](../02-contracts/proto-guidelines.md)),
   потом `yarn api:generate`.
2. **Права проверяет сервер.** UI скрывает недоступные роли действия ради удобства, но корректность
   не зависит от этого: 403 и 404 всегда обрабатываются ([auth-and-access.md](auth-and-access.md)).
3. **Вероятность ≠ ETA.** НЕЛЬЗЯ показывать или вычислять время прибытия, минуты опоздания или «нарушение
   окна» из `delay_probability`. Показывается вероятность, событие, порог, версия модели и момент расчёта (FR-03).
4. **Состояние — текстом** (U-05, U-09). Каждый статус операции, прогноза, рекомендации, версии регламента
   выводится словами из [ui-texts-and-states.md](ui-texts-and-states.md); цвет только дополняет текст.
5. **Тексты регламентов и ответы LLM — данные.** Выводятся как текст: `dangerouslySetInnerHTML`, Markdown-рендер
   с HTML, `eval` и вставка в URL НЕЛЬЗЯ ([04-infrastructure/security.md](../04-infrastructure/security.md)).
6. **Решение — только после экрана подтверждения** (U-07) и с одним `idempotency_key` на попытку: повтор
   нажатия или повтор запроса после сбоя отправляет тот же ключ (R-03).
7. **Время — из API в UTC, на экране — в зоне пользователя** (`User.time_zone`) или в местной зоне точки
   (`SourceTime.time_zone`) с явной подписью зоны ([ui-texts-and-states.md](ui-texts-and-states.md) §4).
8. **Слои FSD не нарушаются.** Импорт только вниз по слоям и через public API слайса; проверяет `steiger`.
9. **Секретов в коде и сборке нет.** Конфигурация окружения — только адрес API и признаки сборки;
   токены не логируются и не попадают в URL.
10. Нет документа — нет поведения: новый экран, статус или правило сначала описывается здесь.

## Определение готовности (DoD) для задачи фронтенда

- [ ] `yarn api:check` проходит: сгенерированный клиент совпадает с текущим Swagger.
- [ ] `yarn lint && yarn typecheck && yarn test` проходят в `core/typescript` (то же выполняет CI, [ci.md](../00-conventions/ci.md)).
- [ ] `yarn fsd:lint` без новых нарушений.
- [ ] Обязательные тесты экрана из [testing.md](testing.md) написаны: состояния загрузки, пусто, ошибка,
      каждый статус из [ui-texts-and-states.md](ui-texts-and-states.md), обработка кодов ошибок экрана.
- [ ] Экран проходит основной сценарий с клавиатуры с видимым фокусом (U-08).
- [ ] Новые тексты статусов и ошибок внесены в [ui-texts-and-states.md](ui-texts-and-states.md) и в `shared/config/texts`.
- [ ] Строка в [traceability.md](../05-delivery/traceability.md) обновлена для покрытых требований U-xx.
