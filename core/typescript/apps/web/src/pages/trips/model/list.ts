import { useSessionStore } from "@/entities/session";
import { useDeskGuard, useFilters, useList } from "@/shared/lib";
import { statuses } from "@/shared/config";
export function useTrips() {
  const s = useSessionStore(),
    f = useFilters();
  const list = useList(f.key, (page, signal) =>
    s.api.listTrips(
      {
        ...page,
        statuses: f.many("status", statuses.TripStatus),
        recipient_id: f.read("recipient"),
        desk_id: f.read("desk"),
        external_trip_id_prefix: f.read("prefix"),
      },
      { signal },
    ),
  );
  useDeskGuard(f, list.resource.error);
  return { list, s, f, items: list.pages.flatMap((p) => p.trips ?? []) };
}
