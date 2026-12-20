import { Select, TextInput } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Recipient } from "@/entities/recipient";
import { Freshness } from "@/entities/visit";
import { Block, choices, Rows, StatusBadge } from "@/shared/ui";
import { statuses, routes, path } from "@/shared/config";
import { source, stamp } from "@/shared/lib";
import { useTrips } from "../model/list";
export const Component = observer(function Trips() {
  const { s, f, list, items } = useTrips();
  return (
    <Block
      filters={
        <>
          <TextInput
            label="Начало номера рейса"
            value={f.read("prefix") ?? ""}
            onChange={(e) => f.change("prefix")(e.currentTarget.value)}
          />
          <Select
            clearable
            label="Статус рейса"
            value={f.read("status") ?? null}
            data={choices(statuses.TripStatus)}
            onChange={f.change("status")}
          />
          <Recipient api={s.api} value={f.read("recipient")} onChange={f.change("recipient")} />
          <Select
            clearable
            label="Участок"
            data={
              s.analyst
                ? [...new Set(items.flatMap((x) => (x.desk_id ? [x.desk_id] : [])))]
                : s.user?.desks?.map((d) => ({ label: d.name!, value: d.id! }))
            }
            value={f.read("desk") ?? null}
            onChange={f.change("desk")}
          />
        </>
      }
      {...list}
      zone={s.zone}
      title="Рейсы"
      empty={!items.length ? "Рейсов по выбранным условиям нет" : undefined}
    >
      <Rows
        headers={["Рейс", "Статус", "Заказчик", "Начало", "Точек", "Актуальность", "Обновлён"]}
        rows={items.map((t) => ({
          id: t.id,
          to: path(routes.trip, t.id),
          cells: [
            t.external_trip_id,
            <StatusBadge value={t.status} />,
            t.customer_name,
            source(t.trip_start, s.zone),
            t.visit_count ?? 0,
            <Freshness data={t.freshness} zone={s.zone} />,
            stamp(t.updated_at, s.zone),
          ],
        }))}
      />
    </Block>
  );
});
