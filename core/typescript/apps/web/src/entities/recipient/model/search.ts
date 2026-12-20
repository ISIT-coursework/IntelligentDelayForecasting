import { useState } from "react";
import { useDebouncedValue } from "@mantine/hooks";
import { useList } from "@/shared/lib";
import type { Api } from "@idf/api";
export function useRecipients(api: Api) {
  const [search, setSearch] = useState("");
  const [query] = useDebouncedValue(search, 200);
  const list = useList(query, (page, signal) =>
    api.listRecipients({ ...page, query: query || undefined }, { signal }),
  );
  return { list, setSearch };
}
