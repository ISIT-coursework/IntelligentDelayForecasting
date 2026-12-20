import { routes } from "@/shared/config";
import { useState } from "react";
import { Button, FileInput, Modal, Stack, Text, Textarea, TextInput } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Recipient } from "@/entities/recipient";
import { date } from "@/shared/lib";
import { ErrorAlert } from "@/shared/ui";
import { titles, useAction, useDownload, type Options } from "../model/action";
export function RegulationAction(props: Options) {
  const [opened, set] = useState(false);
  return (
    <>
      <Button
        size={props.version ? "compact-sm" : "sm"}
        variant={props.kind === "upload" || props.kind === "create" ? "filled" : "light"}
        onClick={() => set(true)}
      >
        {titles[props.kind]}
      </Button>
      {opened && <ActionForm options={props} close={() => set(false)} />}
    </>
  );
}
const ActionForm = observer(function ActionForm({
  options,
  close,
}: {
  options: Options;
  close: () => void;
}) {
  const { kind, version: v } = options;
  const { api, form, state, submit } = useAction(options, close);
  const input = form.getInputProps;
  const conflict = state.error?.metadata.conflicting_version_id;
  return (
    <Modal
      opened
      title={titles[kind]}
      onClose={() => {
        if (!state.busy) close();
      }}
    >
      <form onSubmit={submit}>
        <Stack>
          {v && (
            <Text>
              Версия {v.label} · {date(v.effective_from)} —{" "}
              {v.effective_to ? date(v.effective_to) : "бессрочно"}
            </Text>
          )}
          {kind === "create" && (
            <>
              <TextInput label="Название" maxLength={500} {...input("title")} />
              <Recipient
                api={api}
                value={form.values.recipient_id || undefined}
                onChange={(v) => form.setFieldValue("recipient_id", v ?? "")}
                error={
                  typeof form.errors.recipient_id === "string"
                    ? form.errors.recipient_id
                    : undefined
                }
              />
              <TextInput label="Тип документа" maxLength={100} {...input("document_type")} />
              <Textarea label="Область действия" maxLength={2000} {...input("scope_description")} />
            </>
          )}
          {kind === "upload" && (
            <>
              <TextInput label="Метка" maxLength={200} {...input("label")} />
              <TextInput type="date" label="Действует с" {...input("effective_from")} />
              <TextInput type="date" label="Действует по" {...input("effective_to")} />
              <FileInput
                label="Файл"
                description="PDF, DOCX, XML или Markdown до 10 МБ"
                accept=".pdf,.docx,.xml,.md,.markdown"
                {...input("file")}
              />
              <Textarea label="Примечание" maxLength={2000} {...input("notes")} />
            </>
          )}
          {kind === "withdraw" && (
            <Text>
              Версия перестанет использоваться в рекомендациях. Исторические решения сохранят
              ссылку.
            </Text>
          )}
          {(kind === "withdraw" || kind === "reject") && (
            <Textarea label="Причина" maxLength={2000} {...input("reason")} />
          )}
          {kind === "resolve" && (
            <Textarea label="Решение" maxLength={2000} {...input("resolution")} />
          )}
          <ErrorAlert error={state.error} />
          {conflict && (
            <a href={"#version-" + conflict} onClick={close}>
              Конфликтующая версия
            </a>
          )}
          <Button loading={state.busy} type="submit">
            {kind === "upload" ? "Загрузить" : "Подтвердить"}
          </Button>
          {state.busy && kind === "upload" && "Загрузка…"}
        </Stack>
      </form>
    </Modal>
  );
});
export const Download = observer(function Download({
  doc,
  version,
}: {
  doc: string;
  version: string;
}) {
  const { state, download } = useDownload();
  return (
    <>
      <Button
        size="compact-sm"
        variant="subtle"
        loading={state.busy}
        onClick={() => void download(doc, version)}
      >
        Скачать оригинал
      </Button>
      <ErrorAlert returnTo={routes.regulations} error={state.error} />
    </>
  );
});
