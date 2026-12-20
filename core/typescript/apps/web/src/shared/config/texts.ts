import type * as API from "@idf/api";
function assertNever(v: never): never {
  throw Error("Неизвестный статус " + String(v));
}
export const errors: Record<string, string> = {
  prediction_service_unavailable: "Сервис прогноза недоступен",
  prediction_request_expired: "Сервис прогноза не ответил вовремя",
  prediction_input_invalid: "Недостаточно данных для расчёта",
  prediction_rejected_invalid: "Результат модели отклонён как некорректный",
  visit_completed: "Посещение завершено",
  visit_cancelled: "Посещение отменено",
  trip_cancelled: "Рейс отменён",
  no_telemetry: "Нет координат транспорта",
  planned_time_passed: "Плановое время прибытия прошло — модель не применяется",
  no_snapshot_yet: "Данные рейса ещё не обработаны",
  validation_failed: "Проверьте значения полей",
  unauthenticated: "Сеанс завершён, войдите снова",
  permission_denied: "Недостаточно прав для этой операции",
  payload_too_large: "Файл слишком большой (не более 10 МБ)",
  too_many_attempts: "Слишком много попыток входа. Повторите позже",
  dependency_unavailable: "Сервис временно недоступен",
  deadline_exceeded: "Сервер не ответил вовремя. Повторите действие",
  timeout: "Сервер не ответил вовремя. Повторите действие",
  network_error: "Нет связи с сервером",
  internal: "Внутренняя ошибка. Сообщите код запроса администратору",
  bad_gateway: "Внутренняя ошибка. Сообщите код запроса администратору",
  required: "Заполните поле",
  invalid_format: "Неверный формат",
  invalid_time_format: "Неверный формат",
  too_long: "Слишком длинное значение",
  too_short: "Слишком короткое значение",
  out_of_range: "Значение вне допустимого диапазона",
  not_allowed: "Недопустимое значение",
  unknown_field: "Недопустимое значение",
  plan_version_conflict:
    "План рейса изменился (текущая версия {current_plan_version}). Обновите карточку и примите решение заново",
  situation_closed: "Ситуация уже закрыта",
  visit_not_actionable: "Посещение завершено или отменено — решение с операцией невозможно",
  operation_in_progress: "По этой точке уже выполняется операция того же вида",
  reschedule_insufficient_data: "Недостаточно данных для переноса: {missing_fields}",
  reschedule_window_invalid: "Начало окна должно быть в будущем и раньше конца",
  plan_change_invalid: "Проверьте изменения посещений",
  decision_parameters_mismatch: "Параметры не соответствуют виду решения",
  recommendation_situation_mismatch: "Рекомендация относится к другой ситуации",
  idempotency_key_reused:
    "Это решение уже отправлялось с другими параметрами. Проверьте и отправьте снова (создаётся новый ключ)",
  operation_not_reconcilable: "Сверка не требуется: операция в состоянии «{state}»",
  version_label_taken: "Метка уже используется в этом документе",
  unsupported_format: "Формат не поддерживается: PDF, DOCX, XML, Markdown",
  file_signature_mismatch: "Содержимое файла не соответствует формату",
  effective_period_invalid: "Дата окончания раньше даты начала",
  effective_period_overlap: "Период пересекается с опубликованной версией",
  version_invalid_state:
    "Действие недоступно: версия уже в статусе «{current_status}». Список обновлён",
  index_attempts_exhausted:
    "Попытки индексации исчерпаны. Отклоните версию и загрузите исправленный файл",
  issue_already_resolved: "Проблема уже отмечена решённой",
  forecast_not_applicable: "Прогноз не применяется: рейс завершён, отменён или нет ожидаемых точек",
  period_invalid: "Дата начала позже даты окончания",
  period_too_long: "Период слишком длинный",
  invalid_credentials: "Неверный логин или пароль",
  user_disabled: "Учётная запись заблокирована. Обратитесь к администратору",
  clickhouse: "Аналитика временно недоступна. Оперативная работа не затронута",
  s3: "Хранилище файлов недоступно",
  tms: "ТМС недоступна, повторите позже",
  desk_not_accessible: "Участок недоступен",
};
export const texts = {
  rescheduleReasons: {
    delay_risk: "Риск опоздания",
    recipient_request: "Просьба получателя",
    other: "Другое",
  },
  missing: "Сведения временно недоступны",
  absent: "Объект не найден или недоступен",
  denied: "Нет доступа к разделу",
  noRisk: "нет оценки",
  stale: "Данные устарели",
  emptyQueue: "Ситуаций по выбранным условиям нет",
  save: "Отправить",
  decision: "Принять решение",
  review: "К подтверждению",
  refresh: "Обновить карточку",
  replay: "Решение уже было сохранено ранее",
  saved: "Решение сохранено",
  reconcile: "Сверить с ТМС",
};
export type Status =
  | API.V1ActionKind
  | API.V1AnswerStatus
  | API.V1DecisionKind
  | API.V1DocumentFormat
  | API.V1ForecastAvailability
  | API.V1IssueKind
  | API.V1IssueStatus
  | API.V1OperationKind
  | API.V1OperationState
  | API.V1PriorityLevel
  | API.V1RecommendationOutcome
  | API.V1Role
  | API.V1SituationStatus
  | API.V1SlotStatus
  | API.V1TransitionSource
  | API.V1TripAssessmentStatus
  | API.V1TripStatus
  | API.V1VersionStatus
  | API.V1VisitStatus;
export function describe(value?: Status) {
  switch (value) {
    case undefined:
      return { label: texts.missing, color: "gray", detail: "" };
    case "ACTION_KIND_PLAN_CHANGE":
      return { label: "Изменить план", color: "gray", detail: "" };
    case "ACTION_KIND_RECEPTION_RESCHEDULE":
      return { label: "Перенести приёмку", color: "gray", detail: "" };
    case "ACTION_KIND_NOTIFY_RECIPIENT":
      return { label: "Уведомить получателя", color: "gray", detail: "" };
    case "ACTION_KIND_NO_ACTION":
      return { label: "Без действий", color: "gray", detail: "" };
    case "ACTION_KIND_OTHER":
      return { label: "Другое действие", color: "gray", detail: "" };
    case "ANSWER_STATUS_GROUNDED":
      return { label: "Есть подтверждённые основания", color: "green", detail: "" };
    case "ANSWER_STATUS_INSUFFICIENT_CONTEXT":
      return { label: "Недостаточно сведений для рекомендации", color: "orange", detail: "" };
    case "ANSWER_STATUS_CONFLICTING_SOURCES":
      return {
        label: "Положения регламентов противоречат друг другу",
        color: "orange",
        detail: "",
      };
    case "ANSWER_STATUS_NO_SOURCES":
      return {
        label: "Подходящих положений действующих регламентов не найдено",
        color: "orange",
        detail: "",
      };
    case "ANSWER_STATUS_SEARCH_ONLY":
      return {
        label: "Генерация ответа недоступна — показаны найденные фрагменты",
        color: "yellow",
        detail: "",
      };
    case "ANSWER_STATUS_UNAVAILABLE":
      return {
        label: "Поиск по регламентам недоступен: подтверждённых оснований нет",
        color: "red",
        detail: "",
      };
    case "DECISION_KIND_NO_ACTION":
      return { label: "Без действий", color: "gray", detail: "" };
    case "DECISION_KIND_PLAN_CHANGE":
      return { label: "Изменить план", color: "gray", detail: "" };
    case "DECISION_KIND_RECEPTION_RESCHEDULE":
      return { label: "Перенести приёмку", color: "gray", detail: "" };
    case "DOCUMENT_FORMAT_PDF":
      return { label: "PDF", color: "gray", detail: "" };
    case "DOCUMENT_FORMAT_DOCX":
      return { label: "DOCX", color: "gray", detail: "" };
    case "DOCUMENT_FORMAT_XML":
      return { label: "XML", color: "gray", detail: "" };
    case "DOCUMENT_FORMAT_MARKDOWN":
      return { label: "Markdown", color: "gray", detail: "" };
    case "FORECAST_AVAILABILITY_AVAILABLE":
      return { label: "Прогноз актуален", color: "gray", detail: "" };
    case "FORECAST_AVAILABILITY_PENDING":
      return { label: "Прогноз рассчитывается", color: "yellow", detail: "" };
    case "FORECAST_AVAILABILITY_UNAVAILABLE":
      return {
        label: "Прогноз недоступен (при наличии прежнего — «Устаревший прогноз»)",
        color: "orange",
        detail: "",
      };
    case "FORECAST_AVAILABILITY_NOT_APPLICABLE":
      return { label: "Прогноз не применяется", color: "gray", detail: "" };
    case "ISSUE_KIND_CONFLICTING_SOURCES":
      return { label: "Противоречащие положения", color: "gray", detail: "" };
    case "ISSUE_KIND_MISSING_REGULATION":
      return { label: "Нет действующего регламента", color: "gray", detail: "" };
    case "ISSUE_STATUS_OPEN":
      return { label: "Открыта", color: "orange", detail: "" };
    case "ISSUE_STATUS_RESOLVED":
      return { label: "Решена", color: "gray", detail: "" };
    case "OPERATION_KIND_PLAN_CHANGE":
      return { label: "Изменение плана", color: "gray", detail: "" };
    case "OPERATION_KIND_RECEPTION_RESCHEDULE":
      return { label: "Перенос приёмки", color: "gray", detail: "" };
    case "OPERATION_STATE_PREPARED":
      return {
        label: "Подготовлена",
        color: "yellow",
        detail: "Решение сохранено, запрос ждёт отправки в ТМС",
      };
    case "OPERATION_STATE_SENDING":
      return { label: "Отправляется", color: "blue", detail: "Запрос передаётся в ТМС" };
    case "OPERATION_STATE_ACCEPTED":
      return {
        label: "Принята ТМС",
        color: "blue",
        detail: "ТМС приняла запрос, исполнение не подтверждено",
      };
    case "OPERATION_STATE_PENDING":
      return { label: "Выполняется", color: "blue", detail: "ТМС обрабатывает запрос" };
    case "OPERATION_STATE_CONFIRMED":
      return { label: "Исполнена", color: "green", detail: "ТМС подтвердила изменение" };
    case "OPERATION_STATE_REJECTED":
      return {
        label: "Отклонена ТМС",
        color: "red",
        detail: "ТМС отказала; причина — в последнем переходе",
      };
    case "OPERATION_STATE_UNKNOWN":
      return {
        label: "Исход неизвестен",
        color: "red",
        detail:
          "ТМС могла принять запрос, ответ не получен. Повторная отправка запрещена до сверки",
      };
    case "OPERATION_STATE_FAILED":
      return {
        label: "Не доставлена",
        color: "red",
        detail: "Попытки отправки исчерпаны, запрос в ТМС не попал",
      };
    case "PRIORITY_LEVEL_LOW":
      return { label: "Низкий", color: "gray", detail: "" };
    case "PRIORITY_LEVEL_MEDIUM":
      return { label: "Средний", color: "yellow", detail: "" };
    case "PRIORITY_LEVEL_HIGH":
      return { label: "Высокий", color: "orange", detail: "" };
    case "PRIORITY_LEVEL_CRITICAL":
      return { label: "Критический", color: "red", detail: "" };
    case "RECOMMENDATION_OUTCOME_NONE":
      return { label: "Без рекомендации", color: "gray", detail: "" };
    case "RECOMMENDATION_OUTCOME_ACCEPTED":
      return { label: "Рекомендация принята", color: "gray", detail: "" };
    case "RECOMMENDATION_OUTCOME_MODIFIED":
      return { label: "Рекомендация изменена", color: "gray", detail: "" };
    case "RECOMMENDATION_OUTCOME_REJECTED":
      return { label: "Рекомендация отклонена", color: "gray", detail: "" };
    case "ROLE_DISPATCHER":
      return { label: "Диспетчер", color: "gray", detail: "" };
    case "ROLE_ANALYST":
      return { label: "Аналитик", color: "gray", detail: "" };
    case "ROLE_TMS_INTEGRATION":
      return { label: "ТМС", color: "gray", detail: "" };
    case "ROLE_TELEMATICS_INTEGRATION":
      return { label: "Телематика", color: "gray", detail: "" };
    case "SITUATION_STATUS_OPEN":
      return { label: "Открыта", color: "orange", detail: "" };
    case "SITUATION_STATUS_DECIDED":
      return { label: "Решение принято", color: "blue", detail: "" };
    case "SITUATION_STATUS_CLOSED":
      return { label: "Закрыта", color: "gray", detail: "" };
    case "SLOT_STATUS_NONE":
      return { label: "Слот не подтверждён", color: "gray", detail: "" };
    case "SLOT_STATUS_CONFIRMED":
      return { label: "Слот подтверждён ТМС", color: "gray", detail: "" };
    case "TRANSITION_SOURCE_SUBMIT_RESPONSE":
      return { label: "Ответ на отправку", color: "gray", detail: "" };
    case "TRANSITION_SOURCE_TMS_CALLBACK":
      return { label: "Уведомление ТМС", color: "gray", detail: "" };
    case "TRANSITION_SOURCE_RECONCILIATION":
      return { label: "Сверка", color: "gray", detail: "" };
    case "TRANSITION_SOURCE_SYSTEM":
      return { label: "Система", color: "gray", detail: "" };
    case "TRIP_ASSESSMENT_STATUS_AVAILABLE":
      return { label: "{event.description}: {value} (метод {method})", color: "gray", detail: "" };
    case "TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED":
      return {
        label:
          "Общая оценка рейса не рассчитывается: метод не утверждён. Смотрите оценки по точкам",
        color: "gray",
        detail: "",
      };
    case "TRIP_ASSESSMENT_STATUS_INSUFFICIENT_DATA":
      return {
        label: "Недостаточно данных: оценено {covered_visits} из {pending_visits} точек",
        color: "gray",
        detail: "",
      };
    case "TRIP_STATUS_PLANNED":
      return { label: "Запланирован", color: "gray", detail: "" };
    case "TRIP_STATUS_IN_PROGRESS":
      return { label: "В пути", color: "gray", detail: "" };
    case "TRIP_STATUS_COMPLETED":
      return { label: "Завершён", color: "gray", detail: "" };
    case "TRIP_STATUS_CANCELLED":
      return { label: "Отменён", color: "gray", detail: "" };
    case "VERSION_STATUS_UPLOADED":
      return { label: "Загружена", color: "yellow", detail: "" };
    case "VERSION_STATUS_INDEXING":
      return { label: "Индексируется", color: "blue", detail: "" };
    case "VERSION_STATUS_INDEX_FAILED":
      return { label: "Ошибка индексации", color: "red", detail: "" };
    case "VERSION_STATUS_INDEXED":
      return { label: "Готова к публикации", color: "blue", detail: "" };
    case "VERSION_STATUS_REJECTED":
      return { label: "Отклонена", color: "gray", detail: "" };
    case "VERSION_STATUS_PUBLISHED":
      return { label: "Опубликована", color: "green", detail: "" };
    case "VERSION_STATUS_WITHDRAWN":
      return { label: "Снята", color: "gray", detail: "" };
    case "VISIT_STATUS_PENDING":
      return { label: "Ожидается", color: "gray", detail: "" };
    case "VISIT_STATUS_ARRIVED":
      return { label: "Прибыл", color: "gray", detail: "" };
    case "VISIT_STATUS_COMPLETED":
      return { label: "Завершено", color: "gray", detail: "" };
    case "VISIT_STATUS_SKIPPED":
      return { label: "Пропущено", color: "gray", detail: "" };
    case "VISIT_STATUS_CANCELLED":
      return { label: "Отменено", color: "gray", detail: "" };
    default:
      return assertNever(value);
  }
}
export const label = (v?: Status) => describe(v).label;
export const statuses = {
  ActionKind: [
    "ACTION_KIND_PLAN_CHANGE",
    "ACTION_KIND_RECEPTION_RESCHEDULE",
    "ACTION_KIND_NOTIFY_RECIPIENT",
    "ACTION_KIND_NO_ACTION",
    "ACTION_KIND_OTHER",
  ],
  AnswerStatus: [
    "ANSWER_STATUS_GROUNDED",
    "ANSWER_STATUS_INSUFFICIENT_CONTEXT",
    "ANSWER_STATUS_CONFLICTING_SOURCES",
    "ANSWER_STATUS_NO_SOURCES",
    "ANSWER_STATUS_SEARCH_ONLY",
    "ANSWER_STATUS_UNAVAILABLE",
  ],
  DecisionKind: [
    "DECISION_KIND_NO_ACTION",
    "DECISION_KIND_PLAN_CHANGE",
    "DECISION_KIND_RECEPTION_RESCHEDULE",
  ],
  DocumentFormat: [
    "DOCUMENT_FORMAT_PDF",
    "DOCUMENT_FORMAT_DOCX",
    "DOCUMENT_FORMAT_XML",
    "DOCUMENT_FORMAT_MARKDOWN",
  ],
  ForecastAvailability: [
    "FORECAST_AVAILABILITY_AVAILABLE",
    "FORECAST_AVAILABILITY_PENDING",
    "FORECAST_AVAILABILITY_UNAVAILABLE",
    "FORECAST_AVAILABILITY_NOT_APPLICABLE",
  ],
  IssueKind: ["ISSUE_KIND_CONFLICTING_SOURCES", "ISSUE_KIND_MISSING_REGULATION"],
  IssueStatus: ["ISSUE_STATUS_OPEN", "ISSUE_STATUS_RESOLVED"],
  OperationKind: ["OPERATION_KIND_PLAN_CHANGE", "OPERATION_KIND_RECEPTION_RESCHEDULE"],
  OperationState: [
    "OPERATION_STATE_PREPARED",
    "OPERATION_STATE_SENDING",
    "OPERATION_STATE_ACCEPTED",
    "OPERATION_STATE_PENDING",
    "OPERATION_STATE_CONFIRMED",
    "OPERATION_STATE_REJECTED",
    "OPERATION_STATE_UNKNOWN",
    "OPERATION_STATE_FAILED",
  ],
  PriorityLevel: [
    "PRIORITY_LEVEL_LOW",
    "PRIORITY_LEVEL_MEDIUM",
    "PRIORITY_LEVEL_HIGH",
    "PRIORITY_LEVEL_CRITICAL",
  ],
  RecommendationOutcome: [
    "RECOMMENDATION_OUTCOME_NONE",
    "RECOMMENDATION_OUTCOME_ACCEPTED",
    "RECOMMENDATION_OUTCOME_MODIFIED",
    "RECOMMENDATION_OUTCOME_REJECTED",
  ],
  Role: ["ROLE_DISPATCHER", "ROLE_ANALYST", "ROLE_TMS_INTEGRATION", "ROLE_TELEMATICS_INTEGRATION"],
  SituationStatus: ["SITUATION_STATUS_OPEN", "SITUATION_STATUS_DECIDED", "SITUATION_STATUS_CLOSED"],
  SlotStatus: ["SLOT_STATUS_NONE", "SLOT_STATUS_CONFIRMED"],
  TransitionSource: [
    "TRANSITION_SOURCE_SUBMIT_RESPONSE",
    "TRANSITION_SOURCE_TMS_CALLBACK",
    "TRANSITION_SOURCE_RECONCILIATION",
    "TRANSITION_SOURCE_SYSTEM",
  ],
  TripAssessmentStatus: [
    "TRIP_ASSESSMENT_STATUS_AVAILABLE",
    "TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED",
    "TRIP_ASSESSMENT_STATUS_INSUFFICIENT_DATA",
  ],
  TripStatus: [
    "TRIP_STATUS_PLANNED",
    "TRIP_STATUS_IN_PROGRESS",
    "TRIP_STATUS_COMPLETED",
    "TRIP_STATUS_CANCELLED",
  ],
  VersionStatus: [
    "VERSION_STATUS_UPLOADED",
    "VERSION_STATUS_INDEXING",
    "VERSION_STATUS_INDEX_FAILED",
    "VERSION_STATUS_INDEXED",
    "VERSION_STATUS_REJECTED",
    "VERSION_STATUS_PUBLISHED",
    "VERSION_STATUS_WITHDRAWN",
  ],
  VisitStatus: [
    "VISIT_STATUS_PENDING",
    "VISIT_STATUS_ARRIVED",
    "VISIT_STATUS_COMPLETED",
    "VISIT_STATUS_SKIPPED",
    "VISIT_STATUS_CANCELLED",
  ],
} as const;
