import { Alert, Button, Group, Paper, Stack, Text, Title } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Link } from "react-router";
import type { V1Decision, V1TmsOperation } from "@idf/api";
import { useReconcile } from "@/features/reconcile-operation";
import { canReconcile } from "@/entities/operation";
import { useSessionStore } from "@/entities/session";
import { routes, path, label, texts, describe } from "@/shared/config";
import { StatusBadge, ErrorAlert } from "@/shared/ui";
import { stamp, windowText } from "@/shared/lib";
export const OperationsPanel = observer(function OperationsPanel({
  decisions,
  operations,
  refresh,
}: {
  decisions?: V1Decision[];
  operations?: V1TmsOperation[];
  refresh?: () => Promise<void>;
}) {
  const s = useSessionStore(),
    { state, reconcile } = useReconcile();
  return (
    <Stack aria-live="polite">
      <Title order={3}>Решения и операции ТМС</Title>
      {!decisions?.length && !operations?.length && <Text>{texts.missing}</Text>}
      {decisions?.map((d) => (
        <Paper withBorder p="lg" key={d.id}>
          <Text fw={700}>
            {label(d.kind)} · {label(d.recommendation_outcome ?? "RECOMMENDATION_OUTCOME_NONE")}
          </Text>
          <Text>{d.rationale}</Text>
          <Text>
            {d.decided_by?.display_name} · {stamp(d.decided_at, s.zone)}
          </Text>
          {d.reschedule && (
            <Text>Предложено · {windowText(d.reschedule.proposed_window, s.zone)}</Text>
          )}
          {refresh && <Link to={path(routes.trace, d.id)}>Трассировка решения</Link>}
        </Paper>
      ))}
      {operations?.map((o) => (
        <Paper withBorder p="lg" key={o.id} id={"operation-" + o.id}>
          <Stack gap="xs">
            <Group>
              <StatusBadge value={o.state} />
              <b>{label(o.kind)}</b>
            </Group>
            <Alert color={describe(o.state).color}>{describe(o.state).detail}</Alert>
            <Text>
              Отправок {o.submit_attempts ?? 0} · Сверок {o.reconcile_attempts ?? 0} · Следующая
              попытка {stamp(o.next_attempt_at, s.zone)}
            </Text>
            {o.last_error && <Text c="red">{o.last_error}</Text>}
            {o.confirmed_window && (
              <Text>
                Подтверждено ТМС · {windowText(o.confirmed_window, s.zone)} · {o.confirmed_slot_id}
              </Text>
            )}
            {o.transitions?.map((t, i) => (
              <Text key={i}>
                {stamp(t.at, s.zone)} · {t.from ? label(t.from) : "—"} → {label(t.to)} ·{" "}
                {label(t.source)} · {t.message || t.reason_code}
              </Text>
            ))}
            {refresh && s.dispatcher && canReconcile(o) && (
              <Button
                style={{ alignSelf: "start" }}
                loading={state.busy}
                onClick={() => void reconcile(o.id!, refresh)}
              >
                {texts.reconcile}
              </Button>
            )}
          </Stack>
        </Paper>
      ))}
      <ErrorAlert returnTo={routes.situations} error={state.error} />
    </Stack>
  );
});
