import { useSessionStore } from "@/entities/session";
import { useFilters, useList } from "@/shared/lib";
import { statuses } from "@/shared/config";
export function useIssues() {
  const s = useSessionStore(),
    f = useFilters(),
    states = f.many("status", statuses.IssueStatus, ["ISSUE_STATUS_OPEN"]);
  const list = useList(f.key, (page, signal) =>
    s.api.listRegulationIssues(
      { ...page, statuses: states, recipient_id: f.read("recipient") },
      { signal },
    ),
  );
  return { s, f, states, list, items: list.pages.flatMap((p) => p.issues ?? []) };
}
