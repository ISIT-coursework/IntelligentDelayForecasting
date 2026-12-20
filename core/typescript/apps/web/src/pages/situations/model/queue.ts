import { useSessionStore } from "@/entities/session";
import { useDeskGuard, useFilters, useList, usePolling } from "@/shared/lib";
import { statuses } from "@/shared/config";
export function useQueue() {
  const session = useSessionStore(),
    f = useFilters();
  const states = f.many("status", statuses.SituationStatus, statuses.SituationStatus.slice(0, 2));
  const list = useList(f.key, (page, signal) =>
    session.api.listSituations(
      {
        ...page,
        statuses: states,
        min_priority: f.many("priority", statuses.PriorityLevel)[0],
        recipient_id: f.read("recipient"),
        desk_id: f.read("desk"),
        trip_id: f.read("trip"),
      },
      { signal },
    ),
  );
  const items = list.pages.flatMap((p) => p.situations ?? []);
  usePolling(() => (list.resource.busy ? Promise.resolve() : list.resource.refresh()), 30000);
  useDeskGuard(f, list.resource.error);
  return { session, f, states, list, items };
}
