import { mock, HttpResponse, failure, makeOperation } from "..";
import type {
  V1GetSituationCardResponse,
  V1OperationState,
  V1Decision,
  V1RecordDecisionResponse,
  DecisionServiceRecordDecisionBody,
  V1TmsOperation,
} from "../../gen/data-contracts";
import { uuid7 } from "../../http/client";
import { now, id } from "../situations";
export function decisions(cards: V1GetSituationCardResponse[]) {
  const states: V1OperationState[] = [
    "OPERATION_STATE_UNKNOWN",
    "OPERATION_STATE_PENDING",
    "OPERATION_STATE_PREPARED",
    "OPERATION_STATE_ACCEPTED",
    "OPERATION_STATE_SENDING",
    "OPERATION_STATE_REJECTED",
    "OPERATION_STATE_CONFIRMED",
    "OPERATION_STATE_FAILED",
  ];
  const recorded = new Map<string, V1RecordDecisionResponse>();
  function save(
    c: V1GetSituationCardResponse,
    body: DecisionServiceRecordDecisionBody,
    state: V1OperationState,
    index?: number,
  ) {
    const x = c.situation!;
    const d: V1Decision = {
      ...body,
      id: index === undefined ? uuid7() : id(600 + index),
      trip_id: x.trip_id,
      visit_id: x.visit_id,
      situation_id: x.id,
      decided_at: now(),
      decided_by: { display_name: "Иван Орлов" },
    };
    let operation: V1TmsOperation | undefined;
    if (body.kind !== "DECISION_KIND_NO_ACTION") {
      operation = makeOperation({
        id: index === undefined ? uuid7() : id(700 + index),
        decision_id: d.id,
        trip_id: x.trip_id,
        visit_id: x.visit_id,
        situation_id: x.id,
        state,
        kind: body.plan_change
          ? "OPERATION_KIND_PLAN_CHANGE"
          : "OPERATION_KIND_RECEPTION_RESCHEDULE",
        transitions: [{ to: state, source: "TRANSITION_SOURCE_SYSTEM", at: now() }],
      });
      d.operation_id = operation.id;
      c.operations = [operation, ...(c.operations ?? [])];
    }
    c.decisions = [d, ...(c.decisions ?? [])];
    x.status = "SITUATION_STATUS_DECIDED";
    const response = { decision: d, operation };
    recorded.set(body.idempotency_key, response);
    return response;
  }
  states.forEach((state, i) =>
    save(
      cards[i]!,
      {
        idempotency_key: id(1000 + i),
        kind: "DECISION_KIND_RECEPTION_RESCHEDULE",
        plan_version: "7",
        rationale: "Согласовать новое окно с получателем",
        reschedule: {
          reason_code: "delay_risk",
          proposed_window: { start: now(180), end: now(220) },
        },
      },
      state,
      i,
    ),
  );
  const operations = () => cards.flatMap((c) => c.operations ?? []);
  return [
    mock("ListTmsOperations", ({ request }) => {
      const q = new URL(request.url).searchParams;
      return HttpResponse.json({
        operations: operations().filter(
          (o) =>
            (!q.has("states") || q.getAll("states").includes(o.state!)) &&
            (!q.has("trip_id") || q.get("trip_id") === o.trip_id),
        ),
      });
    }),
    mock("RecordDecision", async ({ params, request }) => {
      const c = cards.find((x) => x.situation?.id === params.situation_id);
      if (!c) return failure(404, "situation_not_found");
      const body = (await request.json()) as DecisionServiceRecordDecisionBody;
      const existing = recorded.get(body.idempotency_key);
      if (existing) return HttpResponse.json({ ...existing, replayed: true });
      if (body.plan_version !== c.trip?.current_plan_version)
        return failure(409, "plan_version_conflict", {
          current_plan_version: c.trip?.current_plan_version,
        });
      return HttpResponse.json(save(c, body, "OPERATION_STATE_ACCEPTED"), { status: 201 });
    }),
    mock("ReconcileTmsOperation", ({ params }) => {
      const o = operations().find((o) => o.id === params.operation_id);
      if (!o) return failure(404, "operation_not_found");
      o.transitions?.push({
        from: o.state,
        to: "OPERATION_STATE_CONFIRMED",
        source: "TRANSITION_SOURCE_RECONCILIATION",
        at: now(),
      });
      o.state = "OPERATION_STATE_CONFIRMED";
      o.reconcile_attempts = (o.reconcile_attempts ?? 0) + 1;
      return HttpResponse.json({ operation: o });
    }),
    mock("GetDecisionTrace", ({ params }) => {
      const c = cards.find((x) => x.decisions?.some((d) => d.id === params.decision_id));
      if (!c) return failure(404, "decision_not_found");
      const decision = c.decisions!.find((d) => d.id === params.decision_id)!;
      return HttpResponse.json({
        decision,
        operation: c.operations?.find((o) => o.decision_id === decision.id),
        recommendation: decision.recommendation_id ? c.latest_recommendation : undefined,
        prediction: c.forecast?.prediction,
        snapshot: { id: id(890), as_of: now(-20), visits: [c.visit] },
        plan_version: { version: decision.plan_version, visits: [c.visit] },
        audit: [
          { at: decision.decided_at, actor: decision.decided_by, summary: "Решение зафиксировано" },
        ],
      });
    }),
  ];
}
