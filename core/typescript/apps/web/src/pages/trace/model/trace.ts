import { useParams } from "react-router";
import { useSessionStore } from "@/entities/session";
import { useResource } from "@/shared/lib";
export function useTrace() {
  const s = useSessionStore(),
    { decisionId: id = "" } = useParams();
  return { s, trace: useResource(id, (signal) => s.api.getDecisionTrace(id, { signal })) };
}
