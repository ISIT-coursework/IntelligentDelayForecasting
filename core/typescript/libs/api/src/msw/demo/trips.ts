import { mock, HttpResponse, failure } from "..";
import type { V1GetSituationCardResponse, V1PlanVersion, V1Visit } from "../../gen/data-contracts";
import { id, now, recipients } from "../situations";
export function tripHandlers(cards: V1GetSituationCardResponse[]) {
  const find = (key: unknown) => cards.find((c) => c.trip?.id === key);
  const queued = new Set<unknown>();
  function visits(c: V1GetSituationCardResponse): V1Visit[] {
    return [
      c.visit!,
      {
        ...c.visit,
        id: id(900 + cards.indexOf(c)),
        recipient: recipients[1],
        sequence: 2,
        planned_arrival: { utc: now(180), time_zone: "Europe/Moscow" },
        reception_window: undefined,
      },
    ];
  }
  function plans(c: V1GetSituationCardResponse): V1PlanVersion[] {
    return ["7", "6"].map((version, i) => ({
      version,
      source: "ТМС",
      trip_id: c.trip?.id,
      received_at: now(-120 - i * 60),
      visits: visits(c),
    }));
  }
  return [
    mock("ListTrips", ({ request }) => {
      const q = new URL(request.url).searchParams;
      return HttpResponse.json({
        trips: cards
          .filter(
            (c) =>
              (!q.get("recipient_id") ||
                visits(c).some((v) => v.recipient?.id === q.get("recipient_id"))) &&
              (!q.has("statuses") || q.getAll("statuses").includes(c.trip!.status!)) &&
              c.trip?.external_trip_id?.startsWith(q.get("external_trip_id_prefix") ?? ""),
          )
          .map((c) => ({ ...c.trip, visit_count: 2 })),
      });
    }),
    mock("GetTrip", ({ params: p }) => {
      const c = find(p.trip_id);
      return c
        ? HttpResponse.json({ trip: c.trip, visits: visits(c), last_position: c.last_position })
        : failure(404, "trip_not_found");
    }),
    mock("GetTripForecast", ({ params: p }) => {
      const c = find(p.trip_id);
      if (!c) return failure(404, "trip_not_found");
      const pending = queued.delete(p.trip_id);
      return HttpResponse.json({
        assessment: c.trip_assessment,
        visits: visits(c).map((v, i) => ({
          ...(pending
            ? { availability: "FORECAST_AVAILABILITY_PENDING" }
            : i
              ? {
                  availability: "FORECAST_AVAILABILITY_UNAVAILABLE",
                  reason_code: "no_snapshot_yet",
                }
              : c.forecast),
          visit_id: v.id,
        })),
      });
    }),
    mock("RefreshTripForecast", ({ params }) => {
      queued.add(params.trip_id);
      return HttpResponse.json({ requested_visits: 2 });
    }),
    mock("ListPlanVersions", ({ params: p }) =>
      HttpResponse.json({ plan_versions: plans(find(p.trip_id)!) }),
    ),
    mock("GetPlanVersion", ({ params: p }) =>
      HttpResponse.json({
        plan_version: plans(find(p.trip_id)!).find((v) => v.version === p.version),
      }),
    ),
    mock("ListPositions", ({ params: p }) =>
      HttpResponse.json({ positions: [find(p.trip_id)?.last_position] }),
    ),
    mock("ListVisitPredictions", ({ params: p }) => {
      const c = find(p.trip_id);
      return HttpResponse.json({
        predictions:
          c?.forecast?.prediction && p.visit_id === c.visit?.id ? [c.forecast.prediction] : [],
      });
    }),
  ];
}
