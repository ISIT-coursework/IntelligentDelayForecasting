import { Select } from "@mantine/core";
import { observer } from "mobx-react-lite";
import type { Api, V1RecipientRef } from "@idf/api";
import { useRecipients } from "../model/search";
export const recipient = (r?: V1RecipientRef) =>
  [r?.code, r?.name].filter(Boolean).join(" · ") || "—";
export const Recipient = observer(function Recipient({
  api,
  value,
  onChange,
  error,
}: {
  api: Api;
  value?: string;
  onChange: (value: string | null) => void;
  error?: string;
}) {
  const { list, setSearch } = useRecipients(api);
  return (
    <Select
      searchable
      clearable
      label="Получатель"
      placeholder="Все получатели"
      data={list.pages
        .flatMap((p) => p.recipients ?? [])
        .map((r) => ({ value: r.id!, label: recipient(r) }))}
      onSearchChange={setSearch}
      value={value ?? null}
      onChange={onChange}
      error={error || list.resource.error?.message}
      nothingFoundMessage="Получатели не найдены"
    />
  );
});
