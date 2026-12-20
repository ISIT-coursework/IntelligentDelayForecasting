import { Group, Table, Text } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Download, RegulationAction, allowed } from "@/features/regulation-actions";
import { Block, StatusBadge } from "@/shared/ui";
import { label } from "@/shared/config";
import { date, size, stamp } from "@/shared/lib";
import { useDocument } from "../model/document";
export const Component = observer(function Document() {
  const { doc, list, s, id, items } = useDocument();
  const refresh = () => list.resource.refresh();
  return (
    <Block resource={doc} title={doc.data?.document?.title ?? "Регламент"} zone={s.zone}>
      {doc.data?.document?.scope_description}
      <Block
        {...list}
        zone={s.zone}
        order={3}
        title="Версии"
        action={s.analyst && <RegulationAction kind="upload" id={id} refresh={refresh} />}
        empty={!items.length ? "Доступных версий нет" : undefined}
      >
        <Table.ScrollContainer minWidth={940}>
          <Table bg="white" withTableBorder horizontalSpacing="md" verticalSpacing="sm" fz="sm">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Версия</Table.Th>
                <Table.Th>Статус и срок действия</Table.Th>
                <Table.Th>Файл и индексация</Table.Th>
                <Table.Th>Действия</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {items.map((v) => (
                <Table.Tr key={v.id} id={"version-" + v.id}>
                  <Table.Td w="21%">
                    <Text size="sm" fw={600}>
                      № {v.number} · {v.label}
                    </Text>
                    {v.notes}
                  </Table.Td>
                  <Table.Td w="26%">
                    <StatusBadge value={v.status} />
                    <Text size="sm">
                      {date(v.effective_from)} —{" "}
                      {v.effective_to ? date(v.effective_to) : "бессрочно"}
                    </Text>
                    {v.published_at && (
                      <Text size="xs" c="dimmed">
                        Опубликовал {v.published_by?.display_name} · {stamp(v.published_at, s.zone)}
                      </Text>
                    )}
                    {v.closed_at && (
                      <Text size="xs" c="dimmed">
                        Закрыл {v.closed_by?.display_name} · {stamp(v.closed_at, s.zone)} ·{" "}
                        {v.close_reason}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td w="28%">
                    {v.file && (
                      <Text size="sm">
                        {v.file.file_name} · {label(v.file.format)} · {size(v.file.size_bytes)}
                      </Text>
                    )}
                    {v.index && (
                      <Text size="xs" c="dimmed">
                        Попытка {v.index.attempt ?? 0} · Страниц {v.index.page_count ?? 0} ·
                        Фрагментов {v.index.chunk_count ?? 0}
                      </Text>
                    )}
                    <Text size="xs" c="red.9">
                      {v.index?.error_message || v.index?.error_code}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Group gap="xs">
                      {s.analyst &&
                        allowed(v.status).map((kind) => (
                          <RegulationAction
                            key={kind}
                            kind={kind}
                            id={id}
                            version={v}
                            refresh={refresh}
                          />
                        ))}
                      <Download doc={id} version={v.id!} />
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Block>
    </Block>
  );
});
