import { useState } from "react";
import { Button, Group, Paper, Stack, Title } from "@mantine/core";
import { observer } from "mobx-react-lite";
import type { V1GetSituationCardResponse } from "@idf/api";
import { Answer } from "@/widgets/recommendation-panel";
import { Request, useHistory } from "@/features/request-recommendation";
import { useSessionStore } from "@/entities/session";
import { Block } from "@/shared/ui";
export const Recommendation = observer(function Recommendation({
  card,
  refresh,
}: {
  card: V1GetSituationCardResponse;
  refresh: () => Promise<void>;
}) {
  const [open, set] = useState(false);
  const s = useSessionStore(),
    id = card.situation!.id!;
  const list = useHistory(id, open);
  const history = list.pages.flatMap((p) => p.recommendations ?? []);
  return (
    <Paper withBorder p="lg">
      <Stack>
        <Group justify="space-between">
          <Title order={3}>Рекомендация</Title>{" "}
          <Button variant="subtle" onClick={() => set(!open)}>
            {open ? "Скрыть историю" : "История рекомендаций"}
          </Button>
        </Group>
        <Answer value={card.latest_recommendation} zone={s.zone} />
        {s.dispatcher && card.situation?.status !== "SITUATION_STATUS_CLOSED" && (
          <Request
            id={id}
            zone={card.visit?.planned_arrival?.time_zone || s.zone}
            refresh={async () => {
              await refresh();
              if (open) await list.resource.refresh();
            }}
          />
        )}
        {open && (
          <Block {...list} zone={s.zone} empty={!history.length ? "Рекомендаций нет" : undefined}>
            {history.map((v) => (
              <Answer key={v.id} value={v} zone={s.zone} />
            ))}
          </Block>
        )}
      </Stack>
    </Paper>
  );
});
