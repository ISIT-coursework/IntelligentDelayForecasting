import { useLocation } from "react-router";
import { useEffect } from "react";
import { useParams } from "react-router";
import { useSessionStore } from "@/entities/session";
import { useList, useResource, usePolling } from "@/shared/lib";
export function useDocument() {
  const s = useSessionStore(),
    { documentId: id = "" } = useParams();
  const doc = useResource(id, (signal) => s.api.getRegulationDocument(id, { signal }));
  const list = useList(id, (page, signal) => s.api.listRegulationVersions(id, page, { signal }));
  const items = list.pages
    .flatMap((p) => p.versions ?? [])
    .filter((v) => s.analyst || v.status === "VERSION_STATUS_PUBLISHED");
  usePolling(() => (list.resource.busy ? Promise.resolve() : list.resource.refresh()), 10000, {
    enabled: items.some(
      (v) => v.status === "VERSION_STATUS_UPLOADED" || v.status === "VERSION_STATUS_INDEXING",
    ),
  });
  const { hash } = useLocation();
  useEffect(() => {
    if (hash) document.getElementById(hash.slice(1))?.scrollIntoView();
  }, [hash, list.resource.loadedAt]);
  return { doc, list, id, s, items };
}
