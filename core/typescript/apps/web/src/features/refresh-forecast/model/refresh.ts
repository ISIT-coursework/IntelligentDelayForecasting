import { useState, useEffect } from "react";
import { notifications } from "@mantine/notifications";
import type { Api } from "@idf/api";
import { AsyncResource } from "@/shared/lib";
export function useRefreshForecast(api: Api, id: string, refresh: () => Promise<void>) {
  const [state] = useState(() => new AsyncResource<number>());
  const [until, setUntil] = useState(0);
  useEffect(() => () => state.dispose(), [state]);
  async function request() {
    if (state.busy) return;
    const n = await state.load(
      async (signal) => (await api.refreshTripForecast(id, {}, { signal })).requested_visits ?? 0,
    );
    if (n !== undefined) {
      notifications.show({ message: "Запрошен прогноз для " + n + " точек" });
      setUntil(Date.now() + 120000);
      await refresh();
    }
  }
  return { request, state, until };
}
