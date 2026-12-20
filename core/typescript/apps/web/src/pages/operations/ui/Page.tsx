import { MultiSelect, TextInput, Text } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Block, choices, Rows, StatusBadge } from "@/shared/ui";
import { statuses, routes, path, label } from "@/shared/config";
import { stamp } from "@/shared/lib";
import { useOperations } from "../model/list";
export const Component = observer(function Operations() {
  const { s, f, list, states, items } = useOperations();
  return (
    <Block
      filters={
        <>
          <MultiSelect
            label="Состояния"
            data={choices(statuses.OperationState)}
            value={states}
            onChange={f.change("states")}
          />
          <TextInput
            label="ID рейса"
            value={f.read("trip") ?? ""}
            onChange={(e) => f.change("trip")(e.currentTarget.value)}
          />
        </>
      }
      {...list}
      zone={s.zone}
      title="Операции ТМС"
      empty={!items.length ? "Операций нет" : undefined}
    >
      <Rows
        columns="1fr 1fr 285px .9fr 1fr 1fr"
        headers={[
          "Состояние",
          "Вид",
          "Рейс / точка",
          "Отправок / сверок",
          "Обновлена",
          "Следующая попытка",
        ]}
        rows={items.map((o) => ({
          id: o.id,
          to: path(routes.card, o.situation_id),
          cells: [
            <StatusBadge value={o.state} />,
            label(o.kind),
            <Text component="div" size="xs" ff="monospace">
              {o.trip_id}
              <br />
              {o.visit_id}
            </Text>,
            (o.submit_attempts ?? 0) + " / " + (o.reconcile_attempts ?? 0),
            stamp(o.updated_at, s.zone),
            stamp(o.next_attempt_at, s.zone),
          ],
        }))}
      />
    </Block>
  );
});
