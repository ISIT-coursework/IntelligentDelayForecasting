import { Text } from "@mantine/core";
import type { V1DataFreshness, V1Visit } from "@idf/api";
import { label, texts } from "@/shared/config";
import { source, stamp, windowText } from "@/shared/lib";
export function Visit({ v, zone }: { v?: V1Visit; zone: string }) {
  if (!v) return <Text>{texts.missing}</Text>;
  const z = v.planned_arrival?.time_zone || zone;
  return (
    <>
      <Text>Плановое прибытие · {source(v.planned_arrival, zone)}</Text>
      <Text>Окно приёмки · {windowText(v.reception_window, z)}</Text>
      <Text>
        {label(v.slot?.status ?? "SLOT_STATUS_NONE")} {v.slot?.external_slot_id}{" "}
        {v.slot?.status === "SLOT_STATUS_CONFIRMED" && windowText(v.slot.window, z)}
      </Text>
    </>
  );
}
export function Freshness({ data, zone }: { data?: V1DataFreshness; zone: string }) {
  return (
    <Text size="sm" c={data?.stale ? "orange.9" : undefined}>
      {data?.stale ? texts.stale + " · с " : ""}
      {stamp(data?.last_received_at, zone)}
    </Text>
  );
}
