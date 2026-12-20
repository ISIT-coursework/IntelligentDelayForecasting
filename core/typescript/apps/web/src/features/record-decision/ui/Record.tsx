import {
  Button,
  Checkbox,
  Group,
  Modal,
  NativeSelect,
  Paper,
  Stack,
  Text,
  Textarea,
  TextInput,
} from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { observer } from "mobx-react-lite";
import { runInAction } from "mobx";
import { useState, useEffect } from "react";

import type { V1GetSituationCardResponse, V1DecisionKind, V1RecommendationOutcome } from "@idf/api";
import { useSessionStore } from "@/entities/session";
import { recipient } from "@/entities/recipient";
import { texts, label, statuses, routes } from "@/shared/config";
import { windowText, source, stamp } from "@/shared/lib";
import { choices, ErrorAlert } from "@/shared/ui";
import { DecisionModel } from "../model/decision";
export const Record = observer(function Record({
  card,
  refresh,
}: {
  card: V1GetSituationCardResponse;
  refresh: () => Promise<void>;
}) {
  const session = useSessionStore();
  const [m, set] = useState<DecisionModel>();

  useEffect(() => () => m?.dispose(), [m]);
  function close() {
    if (!m?.result.busy) set(undefined);
  }
  const c = m?.card,
    r = c?.latest_recommendation,
    b = m?.payload,
    e = m?.result.error;
  async function send() {
    if (!m) return;
    const result = await m.submit();
    if (result) {
      notifications.show({
        message:
          (result.replayed ? texts.replay : texts.saved) +
          (result.operation ? " · " + label(result.operation.state) : ""),
      });
      close();
      await refresh();
    }
  }
  return (
    <>
      <Button
        onClick={() =>
          set(
            new DecisionModel(
              session.api,
              card,
              card.visit?.planned_arrival?.time_zone || session.zone,
            ),
          )
        }
      >
        {texts.decision}
      </Button>
      <Modal
        opened={!!m}
        title={m?.review ? "Подтверждение решения" : texts.decision}
        onClose={close}
        closeOnEscape={!m?.result.busy}
        closeOnClickOutside={false}
        withCloseButton={!m?.result.busy}
        size="lg"
      >
        {m && (
          <Stack>
            <Text fw={700}>
              Рейс {c?.situation?.external_trip_id} · точка {c?.visit?.sequence} ·{" "}
              {recipient(c?.visit?.recipient)} · план {c?.trip?.current_plan_version}
            </Text>
            {m.review && b ? (
              <Paper withBorder p="lg">
                <Stack>
                  <b>{label(b.kind)}</b>
                  <Text>
                    {b.kind === "DECISION_KIND_NO_ACTION"
                      ? "Запрос в ТМС не отправляется"
                      : "Запрос в ТМС после сохранения решения"}
                  </Text>
                  {b.reschedule && (
                    <>
                      <Text>
                        Предлагаемое окно · {windowText(b.reschedule.proposed_window, m.zone)}
                      </Text>
                      <Text>{windowText(b.reschedule.proposed_window, "UTC")}</Text>
                      <Text>
                        {
                          Object.entries(texts.rescheduleReasons).find(
                            ([key]) => key === m.reason,
                          )?.[1]
                        }{" "}
                        · {m.comment}
                      </Text>
                    </>
                  )}
                  {b.plan_change?.changes.map((v) => {
                    const point = m.visits.find((x) => x.id === v.visit_id);
                    const z = point?.planned_arrival?.time_zone || m.zone;
                    return (
                      <Text key={v.visit_id}>
                        Точка {point?.sequence} · {recipient(point?.recipient)} ·{" "}
                        {v.cancel
                          ? "Отмена посещения"
                          : v.new_sequence
                            ? "Новый номер " + v.new_sequence
                            : stamp(v.new_planned_arrival, z) + " (" + z + ")"}
                      </Text>
                    );
                  })}
                  <Text>
                    {label(b.recommendation_outcome)} {b.recommendation_id}
                  </Text>
                  {r?.citations
                    ?.filter((t) => b.basis_citation_ids?.includes(t.citation_id!))
                    .map((t) => (
                      <Text key={t.citation_id}>
                        {t.document_title} · {t.version_label} · {t.section_path?.join(" / ")}
                      </Text>
                    ))}
                  <Text style={{ whiteSpace: "pre-wrap" }}>Обоснование · {b.rationale}</Text>
                </Stack>
              </Paper>
            ) : (
              <>
                <NativeSelect
                  label="Вид решения"
                  data={choices(statuses.DecisionKind)}
                  value={m.kind}
                  onChange={(event) => m.setKind(event.currentTarget.value as V1DecisionKind)}
                />
                {r && (
                  <NativeSelect
                    label="Рекомендация"
                    data={choices(statuses.RecommendationOutcome)}
                    value={m.outcome}
                    onChange={(event) =>
                      runInAction(() => {
                        m.outcome = event.currentTarget.value as V1RecommendationOutcome;
                      })
                    }
                  />
                )}
                {m.linked && (
                  <Checkbox.Group
                    label="Основания"
                    value={m.basis}
                    onChange={(v) =>
                      runInAction(() => {
                        m.basis = v;
                      })
                    }
                  >
                    {r?.citations?.map((t) => (
                      <Checkbox
                        key={t.citation_id}
                        value={t.citation_id}
                        label={t.document_title + " · " + t.section_path?.join(" / ")}
                      />
                    ))}
                  </Checkbox.Group>
                )}
                {m.kind === "DECISION_KIND_PLAN_CHANGE" && (
                  <>
                    <ErrorAlert error={m.trip.error} retry={() => void m.trip.refresh()} />
                    {m.trip.busy && "Загрузка посещений…"}
                    {m.visits.map((v) => {
                      const id = v.id!,
                        row = m.changes[id] ?? {};
                      return (
                        <Paper withBorder p="lg" key={id}>
                          <Stack>
                            <Text>
                              Точка {v.sequence} · {recipient(v.recipient)} ·{" "}
                              {source(v.planned_arrival, m.zone)}
                            </Text>
                            <TextInput
                              type="number"
                              label="Новый порядок"
                              min={1}
                              max={m.visits.length}
                              disabled={!!row.arrival || row.cancel}
                              value={row.order ?? String(v.sequence)}
                              error={m.fields[id]}
                              onChange={(e) =>
                                runInAction(() => {
                                  m.changes[id] = { order: e.currentTarget.value };
                                })
                              }
                            />
                            <TextInput
                              type="datetime-local"
                              label={
                                "Новое плановое прибытие · " +
                                (v.planned_arrival?.time_zone || m.zone)
                              }
                              value={row.arrival ?? ""}
                              disabled={
                                row.cancel || (!!row.order && Number(row.order) !== v.sequence)
                              }
                              onChange={(e) =>
                                runInAction(() => {
                                  m.changes[id] = { arrival: e.currentTarget.value };
                                })
                              }
                            />
                            <Checkbox
                              label="Отменить посещение"
                              checked={row.cancel ?? false}
                              onChange={(e) =>
                                runInAction(() => {
                                  m.changes[id] = { cancel: e.currentTarget.checked };
                                })
                              }
                            />
                          </Stack>
                        </Paper>
                      );
                    })}
                  </>
                )}
                {m.kind === "DECISION_KIND_RECEPTION_RESCHEDULE" && (
                  <>
                    <Text>Предлагаемое окно · {m.zone}</Text>
                    <TextInput
                      label="Начало"
                      type="datetime-local"
                      value={m.start}
                      error={m.fields.start}
                      onChange={(e) =>
                        runInAction(() => {
                          m.start = e.currentTarget.value;
                        })
                      }
                    />
                    <TextInput
                      label="Конец"
                      type="datetime-local"
                      value={m.end}
                      onChange={(e) =>
                        runInAction(() => {
                          m.end = e.currentTarget.value;
                        })
                      }
                    />
                    <NativeSelect
                      label="Причина"
                      data={Object.entries(texts.rescheduleReasons).map(([value, label]) => ({
                        value,
                        label,
                      }))}
                      value={m.reason}
                      onChange={(e) =>
                        runInAction(() => {
                          m.reason = e.currentTarget.value;
                        })
                      }
                    />
                    <Textarea
                      label="Комментарий"
                      maxLength={2000}
                      value={m.comment}
                      error={m.fields.comment}
                      onChange={(e) =>
                        runInAction(() => {
                          m.comment = e.currentTarget.value;
                        })
                      }
                    />
                  </>
                )}
                <Textarea
                  label="Обоснование"
                  maxLength={4000}
                  value={m.rationale}
                  error={m.fields.rationale}
                  onChange={(e) =>
                    runInAction(() => {
                      m.rationale = e.currentTarget.value;
                    })
                  }
                />
                {m.fields.form && <Text c="red">{m.fields.form}</Text>}
              </>
            )}
            <ErrorAlert returnTo={routes.situations} error={e} />
            {e?.code === "operation_in_progress" && (
              <a href={"#operation-" + e.metadata.operation_id} onClick={close}>
                К операции
              </a>
            )}
            {e?.code === "plan_version_conflict" ? (
              <Button
                onClick={() => {
                  close();
                  void refresh();
                }}
              >
                {texts.refresh}
              </Button>
            ) : m.review ? (
              <Group justify="end">
                <Button
                  variant="default"
                  disabled={m.result.busy}
                  onClick={() =>
                    runInAction(() => {
                      m.review = false;
                    })
                  }
                >
                  Изменить
                </Button>
                <Button loading={m.result.busy} onClick={() => void send()}>
                  {texts.save}
                </Button>
              </Group>
            ) : (
              <Button onClick={() => m.prepare()}>{texts.review}</Button>
            )}
          </Stack>
        )}
      </Modal>
    </>
  );
});
