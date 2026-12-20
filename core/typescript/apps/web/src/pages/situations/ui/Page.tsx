import { MultiSelect, Select, TextInput, Text, Tooltip } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { recipient, Recipient } from "@/entities/recipient";
import { Freshness } from "@/entities/visit";
import { Block, choices, Rows, StatusBadge } from "@/shared/ui";
import { statuses, routes, path, texts } from "@/shared/config";
import { source, percent } from "@/shared/lib";
import { useQueue } from "../model/queue";
export const Component = observer(function Queue() {
  const { session: s, f, states, list, items } = useQueue();
  return (
    <Block
      filters={
        <>
          <MultiSelect
            label="Статус ситуации"
            data={choices(statuses.SituationStatus)}
            value={states}
            onChange={f.change("status")}
          />
          <Recipient api={s.api} value={f.read("recipient")} onChange={f.change("recipient")} />
          <Select
            clearable
            placeholder="Любой"
            label="От приоритета"
            data={choices(statuses.PriorityLevel)}
            value={f.read("priority") ?? null}
            onChange={f.change("priority")}
          />
          <Select
            clearable
            placeholder="Все участки"
            label="Участок"
            data={
              s.analyst
                ? [...new Set(items.flatMap((x) => (x.desk_id ? [x.desk_id] : [])))]
                : s.user?.desks?.map((d) => ({ label: d.name!, value: d.id! }))
            }
            value={f.read("desk") ?? null}
            onChange={f.change("desk")}
          />
          <TextInput
            label="Рейс"
            placeholder="ID рейса"
            value={f.read("trip") ?? ""}
            onChange={(e) => f.change("trip")(e.currentTarget.value)}
          />
        </>
      }
      {...list}
      title="Ситуации"
      zone={s.zone}
      empty={items.length ? undefined : texts.emptyQueue}
    >
      <Rows
        headers={[
          "Приоритет",
          "Причины",
          "Рейс / посещение",
          "Получатель",
          "Плановое прибытие",
          "Риск",
          "Актуальность",
          "Статус",
        ]}
        columns="1.2fr 2fr 1fr 1.2fr 1.32fr .75fr 1.28fr 1.32fr"
        rows={items.map((x) => {
          const reasons = [...(x.reasons ?? [])].sort((a, b) => (b.weight ?? 0) - (a.weight ?? 0));
          return {
            id: x.id,
            to: path(routes.card, x.id),
            cells: [
              <>
                <b>{x.priority_score ?? 0}</b>
                <br />
                <StatusBadge value={x.priority_level} />
              </>,
              <>
                {reasons
                  .slice(0, 2)
                  .map((r) => r.message)
                  .join(" · ")}{" "}
                {reasons.length > 2 && (
                  <Tooltip
                    label={reasons
                      .slice(2)
                      .map((r) => r.message)
                      .join(", ")}
                  >
                    <Text span size="xs" c="blue.8">
                      ещё {reasons.length - 2}
                    </Text>
                  </Tooltip>
                )}
              </>,
              <>
                <Text fw={600} size="sm" c="blue.8">
                  Рейс {x.external_trip_id}
                </Text>
                <Text c="dimmed" size="xs">
                  Точка {x.visit_sequence}
                </Text>
              </>,
              recipient(x.recipient),
              source(x.planned_arrival, s.zone),
              x.delay_probability === undefined ? (
                texts.noRisk
              ) : (
                <>
                  <b>{percent(x.delay_probability)}</b>
                  <Text c="dimmed" size="xs">
                    {x.model_version}
                  </Text>
                </>
              ),
              <Freshness data={x.freshness} zone={s.zone} />,
              <StatusBadge value={x.status} />,
            ],
          };
        })}
      />
    </Block>
  );
});
