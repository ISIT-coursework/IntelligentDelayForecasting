import { useParams } from "react-router";
import { useSessionStore } from "@/entities/session";
import { useFilters, useList, useResource, usePolling } from "@/shared/lib";
import { useRefreshForecast } from "@/features/refresh-forecast";
export function useDetail() {
  const s = useSessionStore(),
    api = s.api,
    { tripId: id = "" } = useParams(),
    f = useFilters();
  const tab = f.read("tab") ?? "points",
    version = f.read("version"),
    visit = f.read("visit");
  const trip = useResource(id, (signal) => api.getTrip(id, { signal }));
  const forecast = useResource(id, (signal) => api.getTripForecast(id, { signal }));
  const queue = useList(id, (page, signal) =>
    api.listSituations({ ...page, trip_id: id, statuses: ["SITUATION_STATUS_OPEN"] }, { signal }),
  );
  const refresh = useRefreshForecast(api, id, () => forecast.refresh());
  usePolling(
    async () => {
      if (Date.now() < refresh.until && !forecast.busy) await forecast.refresh();
    },
    5000,
    {
      enabled:
        refresh.until > Date.now() &&
        !!forecast.data?.visits?.some((v) => v.availability === "FORECAST_AVAILABILITY_PENDING"),
    },
  );
  const plans = useList(
    id,
    (page, signal) => api.listPlanVersions(id, page, { signal }),
    tab === "plans",
  );
  const plan = useResource(
    id + version,
    (signal) => api.getPlanVersion(id, version!, { signal }),
    tab === "plans" && !!version,
  );
  const positions = useList(
    id,
    (page, signal) => api.listPositions(id, page, { signal }),
    tab === "positions",
  );
  const predictions = useList(
    id + visit,
    (page, signal) => api.listVisitPredictions(id, visit!, page, { signal }),
    tab === "history" && !!visit,
  );
  return {
    trip,
    forecast,
    queue,
    refresh,
    plans,
    plan,
    positions,
    predictions,
    f,
    tab,
    version,
    visit,
    s,
  };
}
