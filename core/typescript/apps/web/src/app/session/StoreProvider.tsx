import { useEffect, useState, type ReactNode } from "react";
import { observer } from "mobx-react-lite";
import { Skeleton } from "@mantine/core";
import { SessionContext, SessionStore } from "@/entities/session";
import { ErrorAlert } from "@/shared/ui";
export const StoreProvider = observer(function StoreProvider({
  children,
}: {
  children: ReactNode;
}) {
  const [store] = useState(() => new SessionStore());
  useEffect(() => {
    window.addEventListener("storage", store.storage);
    void store.restore();
    return () => {
      window.removeEventListener("storage", store.storage);
      store.dispose();
    };
  }, [store]);
  return (
    <SessionContext.Provider value={store}>
      {store.restoring ? (
        <Skeleton height={160} />
      ) : store.error ? (
        <ErrorAlert error={store.error} retry={() => void store.restore()} />
      ) : (
        children
      )}
    </SessionContext.Provider>
  );
});
