import type {
  V1Situation,
  V1GetSituationCardResponse,
  V1TmsOperation,
  V1RecipientRef,
  V1Visit,
} from "../gen/data-contracts";
export const id = (i: number) => "01936000-0000-7000-8000-" + String(i).padStart(12, "0");
export const now = (minutes = 0) => new Date(Date.now() + minutes * 60000).toISOString();
export const recipients: V1RecipientRef[] = [
  "РЦ Север",
  "ТК Волга",
  "Склад Восточный",
  "Логистика Урал",
].map((name, i) => ({ name, id: id(i + 101), code: "РЦ-" + (21 + i) }));
export const priorities = [
  "PRIORITY_LEVEL_LOW",
  "PRIORITY_LEVEL_MEDIUM",
  "PRIORITY_LEVEL_HIGH",
  "PRIORITY_LEVEL_CRITICAL",
] as const;
export function makeSituation(overrides: V1Situation = {}, i = 0): V1Situation {
  return {
    id: id(i + 10),
    trip_id: id(i + 210),
    external_trip_id: String(74120 + i),
    visit_id: id(310 + i),
    desk_id: id(1),
    visit_sequence: 1,
    recipient: recipients[i % 4],
    status: "SITUATION_STATUS_OPEN",
    priority_level: priorities[3 - Math.floor(i / 5)],
    priority_score: 98 - i * 4,
    reasons: [
      { message: "Высокий риск задержки", weight: 45 },
      { message: "Близко начало приёмки", weight: 15 },
      { message: "Узкое окно", weight: 10 },
    ],
    planned_arrival: { utc: now(60 + i * 10), time_zone: "Europe/Moscow" },
    delay_probability: i % 4 === 2 ? undefined : (89 - i * 3) / 100,
    model_version: "risk-2.4",
    freshness: { stale: i % 4 === 2, last_received_at: now(i % 4 === 2 ? -86 : -3) },
    ...overrides,
  };
}
export function makeOperation(overrides: V1TmsOperation = {}): V1TmsOperation {
  return {
    id: id(701),
    state: "OPERATION_STATE_UNKNOWN",
    kind: "OPERATION_KIND_RECEPTION_RESCHEDULE",
    submit_attempts: 1,
    updated_at: now(),
    ...overrides,
  };
}
export function makeSituationCard(
  overrides: V1GetSituationCardResponse = {},
  i = 0,
): V1GetSituationCardResponse {
  const situation = makeSituation({}, i);
  const visit: V1Visit = {
    id: situation.visit_id,
    trip_id: situation.trip_id,
    sequence: 1,
    recipient: situation.recipient,
    planned_arrival: situation.planned_arrival,
    status: "VISIT_STATUS_PENDING",
    reception_window: { start: now(50), end: now(120) },
  };
  return {
    situation,
    visit,
    trip: {
      id: situation.trip_id,
      external_trip_id: situation.external_trip_id,
      desk_id: id(1),
      customer_name: "Торговый дом «Вектор»",
      current_plan_version: "7",
      trip_start: { utc: now(-120), time_zone: "Europe/Moscow" },
      updated_at: now(-3),
      freshness: situation.freshness,
      status: "TRIP_STATUS_IN_PROGRESS",
    },
    forecast: {
      visit_id: visit.id,
      availability: "FORECAST_AVAILABILITY_AVAILABLE",
      prediction: {
        id: id(500 + i),
        delay_probability: situation.delay_probability,
        risk_threshold: 0.53,
        above_threshold: (situation.delay_probability ?? 0) >= 0.53,
        event: { description: "Прибытие позже плана" },
        model_version: situation.model_version,
        feature_set_version: "v3",
        produced_at: now(-4),
      },
    },
    trip_assessment: { status: "TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED" },
    last_position: {
      observed_at: { utc: now(-5), time_zone: "Europe/Moscow" },
      point: { lat: 55.75, lon: 37.62 },
    },
    ...overrides,
  };
}
export function fleet() {
  return Array.from({ length: 20 }, (_, i) => {
    const c = makeSituationCard({}, i);
    if (i % 4 === 2)
      c.forecast = {
        visit_id: c.visit?.id,
        availability: "FORECAST_AVAILABILITY_UNAVAILABLE",
        reason_code: "no_telemetry",
      };
    if (i === 5 || i === 9)
      c.forecast = {
        visit_id: c.visit?.id,
        availability:
          i === 5 ? "FORECAST_AVAILABILITY_PENDING" : "FORECAST_AVAILABILITY_NOT_APPLICABLE",
        reason_code: i === 5 ? "no_snapshot_yet" : "visit_completed",
      };
    if (i === 9) c.situation!.status = "SITUATION_STATUS_CLOSED";
    return c;
  });
}
