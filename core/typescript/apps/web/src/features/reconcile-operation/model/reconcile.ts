import { useState } from "react";
import { notifications } from "@mantine/notifications";
import { useSessionStore } from "@/entities/session";
import { AsyncResource } from "@/shared/lib";
import { message } from "@/shared/ui";
import type { V1ReconcileOperationResponse } from "@idf/api";
export function useReconcile() {
  const { api } = useSessionStore();
  const [state] = useState(() => new AsyncResource<V1ReconcileOperationResponse>());
  async function reconcile(id: string, refresh: () => Promise<void>) {
    if (state.busy) return;
    await state.load((signal) => api.reconcileTmsOperation(id, {}, { signal }));
    if (state.error)
      notifications.show({ message: message(state.error), color: "red", autoClose: false });
    else notifications.show({ message: "Сверка выполнена" });
    await refresh();
  }
  return { state, reconcile };
}
