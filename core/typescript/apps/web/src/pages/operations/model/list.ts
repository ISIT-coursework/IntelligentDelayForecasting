import { useSessionStore } from "@/entities/session";
import { active, pending } from "@/entities/operation";
import { useFilters, useList, usePolling } from "@/shared/lib";
import { statuses } from "@/shared/config";
export function useOperations() {
  const s = useSessionStore(),
    f = useFilters(),
    states = f.many("states", statuses.OperationState, active);
  const list = useList(f.key, (page, signal) =>
    s.api.listTmsOperations({ ...page, states, trip_id: f.read("trip") }, { signal }),
  );
  const items = list.pages.flatMap((p) => p.operations ?? []);
  usePolling(() => (list.resource.busy ? Promise.resolve() : list.resource.refresh()), 10000, {
    enabled: items.some(pending),
  });
  return { list, items, s, f, states };
}
