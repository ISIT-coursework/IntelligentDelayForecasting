# Тексты, состояния и форматы

Все строки этого документа живут в `shared/config/texts` (F-10) — по одной функции или таблице на enum.
Отображение enum — только через исчерпывающий `switch` с `assertNever` ([workspace-layout.md](workspace-layout.md) §3).
Цвет — подсказка к тексту, а не замена (U-05): бейдж всегда содержит слово.

Цвета — имена палитры Mantine: `red` — требует действия, `orange` — внимание, `yellow` — ожидание,
`blue` — в работе, `green` — успешно завершено, `gray` — нейтрально или закрыто.

## 1. Статусы

### Ситуация и приоритет

| Значение | Текст | Цвет |
| --- | --- | --- |
| `SITUATION_STATUS_OPEN` | Открыта | orange |
| `SITUATION_STATUS_DECIDED` | Решение принято | blue |
| `SITUATION_STATUS_CLOSED` | Закрыта | gray |
| `PRIORITY_LEVEL_CRITICAL` | Критический | red |
| `PRIORITY_LEVEL_HIGH` | Высокий | orange |
| `PRIORITY_LEVEL_MEDIUM` | Средний | yellow |
| `PRIORITY_LEVEL_LOW` | Низкий | gray |

Причины приоритета показываются текстом сервера (`reasons[].message`), код — только в подсказке.

### Операция ТМС (U-05, FR-12)

FR-12 требует различать четыре исхода: принят, исполнен, отклонён, исход неизвестен. Каждое состояние имеет
краткий текст (бейдж) и пояснение (карточка операции).

| Значение | Текст | Пояснение | Цвет |
| --- | --- | --- | --- |
| `OPERATION_STATE_PREPARED` | Подготовлена | Решение сохранено, запрос ждёт отправки в ТМС | yellow |
| `OPERATION_STATE_SENDING` | Отправляется | Запрос передаётся в ТМС | blue |
| `OPERATION_STATE_ACCEPTED` | Принята ТМС | ТМС приняла запрос, исполнение не подтверждено | blue |
| `OPERATION_STATE_PENDING` | Выполняется | ТМС обрабатывает запрос | blue |
| `OPERATION_STATE_CONFIRMED` | Исполнена | ТМС подтвердила изменение | green |
| `OPERATION_STATE_REJECTED` | Отклонена ТМС | ТМС отказала; причина — в последнем переходе | red |
| `OPERATION_STATE_UNKNOWN` | Исход неизвестен | ТМС могла принять запрос, ответ не получен. Повторная отправка запрещена до сверки | red |
| `OPERATION_STATE_FAILED` | Не доставлена | Попытки отправки исчерпаны, запрос в ТМС не попал | red |

| Значение | Текст |
| --- | --- |
| `OPERATION_KIND_PLAN_CHANGE` | Изменение плана |
| `OPERATION_KIND_RECEPTION_RESCHEDULE` | Перенос приёмки |
| `TRANSITION_SOURCE_SUBMIT_RESPONSE` | Ответ на отправку |
| `TRANSITION_SOURCE_TMS_CALLBACK` | Уведомление ТМС |
| `TRANSITION_SOURCE_RECONCILIATION` | Сверка |
| `TRANSITION_SOURCE_SYSTEM` | Система |

### Решение

| Значение | Текст |
| --- | --- |
| `DECISION_KIND_NO_ACTION` | Без действий |
| `DECISION_KIND_PLAN_CHANGE` | Изменить план |
| `DECISION_KIND_RECEPTION_RESCHEDULE` | Перенести приёмку |
| `RECOMMENDATION_OUTCOME_ACCEPTED` | Рекомендация принята |
| `RECOMMENDATION_OUTCOME_MODIFIED` | Рекомендация изменена |
| `RECOMMENDATION_OUTCOME_REJECTED` | Рекомендация отклонена |
| `RECOMMENDATION_OUTCOME_NONE` | Без рекомендации |

### Прогноз (FR-03, FR-04, U-09, R-05)

| `availability` | Текст | Цвет |
| --- | --- | --- |
| `FORECAST_AVAILABILITY_AVAILABLE` | Прогноз актуален | — (показывается вероятность) |
| `FORECAST_AVAILABILITY_PENDING` | Прогноз рассчитывается | yellow |
| `FORECAST_AVAILABILITY_UNAVAILABLE` | Прогноз недоступен (при наличии прежнего — «Устаревший прогноз») | orange |
| `FORECAST_AVAILABILITY_NOT_APPLICABLE` | Прогноз не применяется | gray |

Причина — `reason_message` из ответа; если пусто — текст по `reason_code`:

| `reason_code` | Текст |
| --- | --- |
| `prediction_service_unavailable` | Сервис прогноза недоступен |
| `prediction_request_expired` | Сервис прогноза не ответил вовремя |
| `prediction_input_invalid` | Недостаточно данных для расчёта |
| `prediction_rejected_invalid` | Результат модели отклонён как некорректный |
| `visit_completed` | Посещение завершено |
| `visit_cancelled` | Посещение отменено |
| `trip_cancelled` | Рейс отменён |
| `no_telemetry` | Нет координат транспорта |
| `planned_time_passed` | Плановое время прибытия прошло — модель не применяется |
| `no_snapshot_yet` | Данные рейса ещё не обработаны |
| другой | Прогноз недоступен (код `{reason_code}`) |

| `TripAssessment.status` | Текст |
| --- | --- |
| `TRIP_ASSESSMENT_STATUS_AVAILABLE` | `{event.description}`: {value} (метод `{method}`) |
| `TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED` | Общая оценка рейса не рассчитывается: метод не утверждён. Смотрите оценки по точкам |
| `TRIP_ASSESSMENT_STATUS_INSUFFICIENT_DATA` | Недостаточно данных: оценено {covered_visits} из {pending_visits} точек |

### Рекомендация (U-09, R-06)

| `AnswerStatus` | Текст | Цвет |
| --- | --- | --- |
| `ANSWER_STATUS_GROUNDED` | Есть подтверждённые основания | green |
| `ANSWER_STATUS_INSUFFICIENT_CONTEXT` | Недостаточно сведений для рекомендации | orange |
| `ANSWER_STATUS_CONFLICTING_SOURCES` | Положения регламентов противоречат друг другу | orange |
| `ANSWER_STATUS_NO_SOURCES` | Подходящих положений действующих регламентов не найдено | orange |
| `ANSWER_STATUS_SEARCH_ONLY` | Генерация ответа недоступна — показаны найденные фрагменты | yellow |
| `ANSWER_STATUS_UNAVAILABLE` | Поиск по регламентам недоступен: подтверждённых оснований нет | red |

| `ActionKind` | Текст |
| --- | --- |
| `ACTION_KIND_PLAN_CHANGE` | Изменить план |
| `ACTION_KIND_RECEPTION_RESCHEDULE` | Перенести приёмку |
| `ACTION_KIND_NOTIFY_RECIPIENT` | Уведомить получателя |
| `ACTION_KIND_NO_ACTION` | Без действий |
| `ACTION_KIND_OTHER` | Другое действие |

### Регламенты

| `VersionStatus` | Текст | Цвет |
| --- | --- | --- |
| `VERSION_STATUS_UPLOADED` | Загружена | yellow |
| `VERSION_STATUS_INDEXING` | Индексируется | blue |
| `VERSION_STATUS_INDEX_FAILED` | Ошибка индексации | red |
| `VERSION_STATUS_INDEXED` | Готова к публикации | blue |
| `VERSION_STATUS_PUBLISHED` | Опубликована | green |
| `VERSION_STATUS_REJECTED` | Отклонена | gray |
| `VERSION_STATUS_WITHDRAWN` | Снята | gray |
| `ISSUE_KIND_CONFLICTING_SOURCES` | Противоречащие положения | — |
| `ISSUE_KIND_MISSING_REGULATION` | Нет действующего регламента | — |
| `ISSUE_STATUS_OPEN` / `ISSUE_STATUS_RESOLVED` | Открыта / Решена | orange / gray |
| `DOCUMENT_FORMAT_PDF` / `_DOCX` / `_XML` / `_MARKDOWN` | PDF / DOCX / XML / Markdown | — |

### Рейс и посещение

| Значение | Текст |
| --- | --- |
| `TRIP_STATUS_PLANNED` / `_IN_PROGRESS` / `_COMPLETED` / `_CANCELLED` | Запланирован / В пути / Завершён / Отменён |
| `VISIT_STATUS_PENDING` / `_ARRIVED` / `_COMPLETED` / `_SKIPPED` / `_CANCELLED` | Ожидается / Прибыл / Завершено / Пропущено / Отменено |
| `SLOT_STATUS_NONE` / `SLOT_STATUS_CONFIRMED` | Слот не подтверждён / Слот подтверждён ТМС |
| `ROLE_DISPATCHER` / `ROLE_ANALYST` | Диспетчер / Аналитик |

## 2. Справочники интерфейса

| Ключ | Значения | Где |
| --- | --- | --- |
| `texts.rescheduleReasons` | `delay_risk` — Риск опоздания; `recipient_request` — Просьба получателя; `other` — Другое | Форма переноса приёмки (G-22) |

## 3. Ошибки API: текст и место показа

Место: **поле** — под полем формы, остальные значения сохраняются (U-06); **форма** — над кнопками формы;
**уведомление** — всплывающее (`@mantine/notifications`), не закрывается само для ошибок; **страница** —
вместо содержимого экрана с кнопкой «Повторить».

Во всех ошибках, кроме ошибок полей, показывается «Код запроса: {request_id}» с кнопкой «Скопировать».

### Общие

| Код | Место | Текст |
| --- | --- | --- |
| `validation_failed` | поле (по `fields[].field`); без поля — форма | Текст по `fields[].code` (ниже); `description` сервера — если есть |
| `unauthenticated` | — | Переход на вход: «Сеанс завершён, войдите снова» |
| `permission_denied` | уведомление | Недостаточно прав для этой операции |
| `*_not_found` на странице | страница | Объект не найден или недоступен |
| `*_not_found` на действии | уведомление | Объект не найден или недоступен. Список обновлён |
| `payload_too_large` | поле файла | Файл слишком большой (не более 10 МБ) |
| `too_many_attempts` | форма | Слишком много попыток. Повторите позже |
| `dependency_unavailable` | по экрану | `tms` — ТМС недоступна, повторите позже; `s3` — Хранилище файлов недоступно; `clickhouse` — Аналитика временно недоступна. Оперативная работа не затронута |
| `deadline_exceeded`, `timeout` | уведомление | Сервер не ответил вовремя. Повторите действие |
| `network_error` | уведомление / страница | Нет связи с сервером |
| `internal`, `bad_gateway`, прочее | уведомление / страница | Внутренняя ошибка. Сообщите код запроса администратору |

| `fields[].code` | Текст у поля |
| --- | --- |
| `required` | Заполните поле |
| `invalid_format`, `invalid_time_format` | Неверный формат |
| `too_long` / `too_short` | Слишком длинное значение / Слишком короткое значение |
| `out_of_range` | Значение вне допустимого диапазона |
| `not_allowed`, `unknown_field` | Недопустимое значение |

### Решения и операции

| Код | Место | Текст |
| --- | --- | --- |
| `plan_version_conflict` | форма | План рейса изменился (текущая версия {current_plan_version}). Обновите карточку и примите решение заново. Кнопка «Обновить карточку» |
| `situation_closed` | форма | Ситуация уже закрыта |
| `visit_not_actionable` | форма | Посещение завершено или отменено — решение с операцией невозможно |
| `operation_in_progress` | форма | По этой точке уже выполняется операция того же вида. Ссылка на операцию |
| `reschedule_insufficient_data` | форма | Недостаточно данных для переноса: {missing_fields} |
| `reschedule_window_invalid` | поле окна | Начало окна должно быть в будущем и раньше конца |
| `plan_change_invalid` | поля таблицы посещений | По `fields` |
| `decision_parameters_mismatch` | форма | Параметры не соответствуют виду решения |
| `recommendation_situation_mismatch` | форма | Рекомендация относится к другой ситуации |
| `idempotency_key_reused` | форма | Это решение уже отправлялось с другими параметрами. Проверьте и отправьте снова (создаётся новый ключ) |
| `operation_not_reconcilable` | уведомление | Сверка не требуется: операция в состоянии «{state}» |

### Регламенты

| Код | Место | Текст |
| --- | --- | --- |
| `version_label_taken` | поле «Метка» | Метка уже используется в этом документе |
| `unsupported_format` | поле файла | Формат не поддерживается: PDF, DOCX, XML, Markdown |
| `file_signature_mismatch` | поле файла | Содержимое файла не соответствует формату |
| `effective_period_invalid` | поле «Действует по» | Дата окончания раньше даты начала |
| `effective_period_overlap` | форма | Период пересекается с опубликованной версией. Ссылка на версию `conflicting_version_id` |
| `version_invalid_state` | уведомление | Действие недоступно: версия уже в статусе «{current_status}». Список обновлён |
| `index_attempts_exhausted` | уведомление | Попытки индексации исчерпаны. Отклоните версию и загрузите исправленный файл |
| `issue_already_resolved` | уведомление | Проблема уже отмечена решённой |

### Прогноз, аналитика, вход

| Код | Место | Текст |
| --- | --- | --- |
| `forecast_not_applicable` | уведомление | Прогноз не применяется: рейс завершён, отменён или нет ожидаемых точек |
| `period_invalid` | поле периода | Дата начала позже даты окончания |
| `period_too_long` | поле периода | Период слишком длинный |
| `invalid_credentials`, `user_disabled` | форма входа | [auth-and-access.md](auth-and-access.md) §1 |

Код без строки в таблице — сообщение сервера (`message`) и код запроса.

## 4. Форматы

| Что | Формат | Пример |
| --- | --- | --- |
| Вероятность | Целые проценты, неразрывный пробел | `53 %`; рядом порог `порог 53 %` |
| Момент (Timestamp) | `DD.MM.YYYY HH:mm` в зоне пользователя (`User.time_zone`) + сокращение зоны при отличии от зоны пользователя | `19.12.2026 14:05` |
| Время точки (`SourceTime`) | В зоне точки (`time_zone`) с подписью; если зона неизвестна — в зоне пользователя с пометкой «(зона точки неизвестна)» | `19.12.2026 14:05 (Екатеринбург, UTC+5)` |
| Окно (`TimeWindow`) | Полуоткрытый интервал | `19.12 14:00 — 16:00` |
| Дата (`google.type.Date`) | `DD.MM.YYYY` | `01.01.2027` |
| Давность | Относительно, с точным временем в подсказке | `12 мин назад` |
| Размер файла | КБ / МБ, один знак | `2,4 МБ` |
| Число | Разделитель тысяч — неразрывный пробел, дробная часть — запятая | `1 000`, `0,53` |

**Запрещено** (правило 3 README): выводить «опоздание N минут», «прибудет в …», «окно будет нарушено»
на основании `delay_probability`.

## 5. Доступность (U-08)

- Видимый фокус у всех интерактивных элементов (`focusRing: 'auto'` темы Mantine, контраст ≥ 3:1).
- Ссылка «Перейти к содержимому» первой в порядке `Tab`.
- Строки таблиц, открывающие объект, — элементы `<a>`; действия — `<button>`; `div` с `onClick` НЕЛЬЗЯ
  (ESLint `jsx-a11y`).
- Диалоги: фокус внутри, `Esc` закрывает (кроме экрана подтверждения во время отправки), фокус возвращается.
- Обновления статуса операции и результата запроса — в области `aria-live="polite"`.
- Поля формы связаны с подписями и текстом ошибки (`aria-describedby`).
