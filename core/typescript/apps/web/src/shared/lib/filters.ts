import { useEffect } from "react";
import type { ApiError } from "@idf/api";
import { notifications } from "@mantine/notifications";
import { errors } from "@/shared/config";
import { useSearchParams } from "react-router";
export function useFilters() {
  const [params, set] = useSearchParams();
  const read = (key: string) => params.get(key) || undefined;
  const change = (key: string) => (value: string | string[] | null) => {
    const copy = new URLSearchParams(params);
    if (value?.length) copy.set(key, String(value));
    else copy.delete(key);
    set(copy);
  };
  function many<T extends string>(key: string, allowed: readonly T[], fallback: readonly T[] = []) {
    const selected = allowed.filter((x) => read(key)?.split(",").includes(x));
    return selected.length ? selected : [...fallback];
  }
  return { read, change, many, key: params.toString() };
}

export function useDeskGuard(f: ReturnType<typeof useFilters>, error?: ApiError) {
  useEffect(() => {
    if (f.read("desk") && error?.code === "desk_not_accessible") {
      notifications.show({
        message: errors.desk_not_accessible + " · " + error.requestId,
        autoClose: false,
      });
      f.change("desk")(null);
    }
  }, [f, error]);
}
