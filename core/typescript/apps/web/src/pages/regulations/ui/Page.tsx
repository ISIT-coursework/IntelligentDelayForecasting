import { TextInput } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Recipient, recipient } from "@/entities/recipient";
import { RegulationAction } from "@/features/regulation-actions";
import { Block, Rows } from "@/shared/ui";
import { path, routes } from "@/shared/config";
import { stamp } from "@/shared/lib";
import { useDocuments } from "../model/list";
export const Component = observer(function Documents() {
  const { s, f, list, items } = useDocuments();
  return (
    <Block
      filters={
        <>
          <TextInput
            label="Название"
            maxLength={200}
            value={f.read("title") ?? ""}
            onChange={(e) => f.change("title")(e.currentTarget.value)}
          />
          <Recipient api={s.api} value={f.read("recipient")} onChange={f.change("recipient")} />
          <TextInput
            label="Тип документа"
            maxLength={100}
            value={f.read("type") ?? ""}
            onChange={(e) => f.change("type")(e.currentTarget.value)}
          />
        </>
      }
      {...list}
      zone={s.zone}
      title="Регламенты"
      empty={!items.length ? "Документов нет" : undefined}
      action={
        s.analyst && <RegulationAction kind="create" refresh={() => list.resource.refresh()} />
      }
    >
      <Rows
        headers={[
          "Название",
          "Получатель",
          "Тип",
          "Опубликовано",
          ...(s.analyst ? ["Черновиков"] : []),
          "Обновлён",
        ]}
        rows={items.map((d) => ({
          id: d.id,
          to: path(routes.document, d.id),
          cells: [
            d.title,
            recipient(d.recipient),
            d.document_type,
            d.published_versions ?? 0,
            ...(s.analyst ? [d.draft_versions ?? 0] : []),
            stamp(d.updated_at, s.zone),
          ],
        }))}
      />
    </Block>
  );
});
