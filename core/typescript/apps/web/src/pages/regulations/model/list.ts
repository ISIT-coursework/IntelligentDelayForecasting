import { useSessionStore } from "@/entities/session";
import { useFilters, useList } from "@/shared/lib";
export function useDocuments() {
  const s = useSessionStore(),
    f = useFilters();
  const list = useList(f.key, (page, signal) =>
    s.api.listRegulationDocuments(
      {
        ...page,
        title_query: f.read("title"),
        document_type: f.read("type"),
        recipient_id: f.read("recipient"),
      },
      { signal },
    ),
  );
  return { list, s, f, items: list.pages.flatMap((p) => p.documents ?? []) };
}
