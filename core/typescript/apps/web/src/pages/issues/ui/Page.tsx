import { MultiSelect } from "@mantine/core";
import { Link } from "react-router";
import { observer } from "mobx-react-lite";
import { Recipient, recipient } from "@/entities/recipient";
import { RegulationAction } from "@/features/regulation-actions";
import { Block, Rows, choices, StatusBadge } from "@/shared/ui";
import { routes, path, statuses, label } from "@/shared/config";
import { stamp } from "@/shared/lib";
import { useIssues } from "../model/issues";
export const Component = observer(function Issues() {
  const { s, f, states, list, items } = useIssues();
  return (
    <Block
      filters={
        <>
          <MultiSelect
            label="Статус"
            value={states}
            data={choices(statuses.IssueStatus)}
            onChange={f.change("status")}
          />
          <Recipient api={s.api} value={f.read("recipient")} onChange={f.change("recipient")} />
        </>
      }
      {...list}
      zone={s.zone}
      title="Проблемы регламентов"
      empty={!items.length ? "Проблем не найдено" : undefined}
    >
      <Rows
        columns="1.25fr 1fr .8fr 1fr 1.15fr 1fr 200px"
        headers={[
          "Проблема",
          "Получатель",
          "Версии",
          "Рекомендация",
          "Описание",
          "Обнаружена",
          "Решение",
        ]}
        rows={items.map((i) => ({
          id: i.id,
          cells: [
            <>
              {label(i.kind)}
              <br /> <StatusBadge value={i.status} />
            </>,
            recipient(i.recipient),
            i.version_ids?.map((v, n) =>
              i.document_by_version?.[v] ? (
                <Link
                  key={v}
                  to={path(routes.document, i.document_by_version[v]) + "#version-" + v}
                >
                  Версия {n + 1}{" "}
                </Link>
              ) : (
                v
              ),
            ),
            i.detected_in_recommendation_id,
            i.description,
            stamp(i.detected_at, s.zone),
            i.status === "ISSUE_STATUS_OPEN" ? (
              <RegulationAction kind="resolve" id={i.id} refresh={() => list.resource.refresh()} />
            ) : (
              i.resolution
            ),
          ],
        }))}
      />
    </Block>
  );
});
