import { it, expect } from "vitest";
import { createApiClient, type DecisionServiceRecordDecisionBody } from "@idf/api";
import { makeSituationCard, mock, HttpResponse } from "@idf/api/msw";
import { server } from "@/shared/testing";
import { DecisionModel } from "@/features/record-decision";
const create = () =>
  new DecisionModel(
    createApiClient({
      baseUrl: location.origin,
      getToken: () => undefined,
      onUnauthenticated: () => {},
    }),
    makeSituationCard(),
    "Asia/Yekaterinburg",
  );
it("R-03 ключ не меняется при сетевом сбое", async () => {
  const keys: string[] = [];
  server.use(
    mock("RecordDecision", async ({ request }) => {
      keys.push(((await request.json()) as DecisionServiceRecordDecisionBody).idempotency_key);
      return HttpResponse.error();
    }),
  );
  const m = create();
  m.rationale = "Контроль";
  m.prepare();
  await m.submit();
  await m.submit();
  m.rationale = "Изменение";
  m.prepare();
  await m.submit();
  expect(keys).toHaveLength(3);
  expect(keys[0]).toBe(keys[1]);
  expect(keys[2]).not.toBe(keys[1]);
});
it("FR-11 окно в UTC, без слота", () => {
  const m = create();
  m.rationale = "Риск";
  m.kind = "DECISION_KIND_RECEPTION_RESCHEDULE";
  m.start = "2099-12-01T10:00";
  m.end = "2099-12-01T11:00";
  m.prepare();
  expect(m.payload?.reschedule?.proposed_window.start).toBe("2099-12-01T05:00:00.000Z");
  expect(m.payload).not.toHaveProperty("plan_change");
});
