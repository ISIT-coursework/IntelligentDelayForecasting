import { cardInterval } from "@/entities/operation";
import { useParams } from "react-router";
import { useSessionStore } from "@/entities/session";
import { usePolling, useResource } from "@/shared/lib";
export function useCard() {
  const { situationId: id = "" } = useParams();
  const session = useSessionStore();
  const card = useResource(id, (signal) => session.api.getSituationCard(id, { signal }));
  usePolling(
    () => (card.busy ? Promise.resolve() : card.refresh()),
    cardInterval(card.data?.operations),
  );
  return { session, card, id };
}
