import { useEffect, useState } from "react";
import { useForm } from "@mantine/form";
import { notifications } from "@mantine/notifications";
import { useNavigate } from "react-router";
import type { Api, V1DocumentFormat, V1DocumentVersion, V1VersionStatus } from "@idf/api";
import { useSessionStore } from "@/entities/session";
import { AsyncResource, dayjs, toProtoDate, date } from "@/shared/lib";
import { errors, routes, texts } from "@/shared/config";
import { message } from "@/shared/ui";
export const titles = {
  create: "Создать документ",
  upload: "Загрузить версию",
  publish: "Опубликовать",
  reject: "Отклонить",
  withdraw: "Снять",
  retry: "Повторить индексацию",
  resolve: "Отметить решённой",
};
export type Action = keyof typeof titles;
export function allowed(status?: V1VersionStatus): Action[] {
  if (status === "VERSION_STATUS_INDEXED") return ["publish", "reject"];
  if (status === "VERSION_STATUS_INDEX_FAILED") return ["retry", "reject"];
  if (status === "VERSION_STATUS_PUBLISHED") return ["withdraw"];
  return [];
}
const formats: Record<string, V1DocumentFormat> = {
  md: "DOCUMENT_FORMAT_MARKDOWN",
  markdown: "DOCUMENT_FORMAT_MARKDOWN",
  xml: "DOCUMENT_FORMAT_XML",
  pdf: "DOCUMENT_FORMAT_PDF",
  docx: "DOCUMENT_FORMAT_DOCX",
};
const format = (file: File) =>
  formats[file.name.match(/\.([a-z0-9]+)$/i)?.[1]?.toLowerCase() ?? ""];
export function fileError(file: File | null) {
  if (!file?.size) return errors.required;
  if (file.size > 10 * 1024 * 1024) return errors.payload_too_large;
  if (file.name.length > 255) return errors.too_long;
  if (!format(file)) return errors.unsupported_format;
  return null;
}
function base64(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("Не удалось прочитать файл"));
    reader.onload = () => resolve((reader.result as string).split(",")[1]!);
    reader.readAsDataURL(file);
  });
}
const initialValues = {
  title: "",
  document_type: "",
  scope_description: "",
  recipient_id: "",
  label: "",
  effective_from: "",
  effective_to: "",
  notes: "",
  file: null as File | null,
  reason: "",
  resolution: "",
};
export type Options = {
  kind: Action;
  id?: string;
  version?: V1DocumentVersion;
  refresh: () => Promise<void>;
};
async function execute(
  api: Api,
  { kind, id = "", version }: Options,
  v: typeof initialValues,
  signal: AbortSignal,
) {
  const vid = version?.id ?? "";
  switch (kind) {
    case "create":
      await api.createRegulationDocument(
        {
          title: v.title,
          document_type: v.document_type,
          recipient_id: v.recipient_id,
          scope_description: v.scope_description || undefined,
        },
        { signal },
      );
      break;
    case "upload":
      await api.uploadRegulationVersion(
        id,
        {
          label: v.label,
          effective_from: toProtoDate(dayjs(v.effective_from)),
          effective_to: v.effective_to ? toProtoDate(dayjs(v.effective_to)) : undefined,
          file_name: v.file!.name,
          format: format(v.file!)!,
          content: await base64(v.file!),
          notes: v.notes || undefined,
        },
        { signal },
      );
      break;
    case "publish": {
      const { closed_previous: p } = await api.publishRegulationVersion(id, vid, {}, { signal });
      if (p) return "Версия " + p.label + " закрыта датой " + date(p.effective_to);
      break;
    }
    case "reject":
      await api.rejectRegulationVersion(id, vid, { reason: v.reason }, { signal });
      break;
    case "withdraw":
      await api.withdrawRegulationVersion(id, vid, { reason: v.reason }, { signal });
      break;
    case "retry":
      await api.retryRegulationIndexing(id, vid, {}, { signal });
      break;
    case "resolve":
      await api.resolveRegulationIssue(id, { resolution: v.resolution }, { signal });
      break;
  }
  return "Изменения сохранены";
}
export function useAction(options: Options, close: () => void) {
  const { api } = useSessionStore(),
    navigate = useNavigate();
  const [state] = useState(() => new AsyncResource<string>());
  useEffect(() => () => state.dispose(), [state]);
  const { kind } = options;
  const form = useForm({
    initialValues,
    validate: (v) => {
      const result: Record<string, string> = {};
      const required =
        kind === "create"
          ? (["title", "document_type", "recipient_id"] as const)
          : kind === "upload"
            ? (["label", "effective_from"] as const)
            : kind === "resolve"
              ? (["resolution"] as const)
              : kind === "withdraw" || kind === "reject"
                ? (["reason"] as const)
                : [];
      for (const field of required) if (!v[field].trim()) result[field] = errors.required!;
      if (kind === "upload") {
        if (v.effective_to && v.effective_to < v.effective_from)
          result.effective_to = errors.effective_period_invalid!;
        const issue = fileError(v.file);
        if (issue) result.file = issue;
      }
      return result;
    },
  });
  const submit = form.onSubmit(async (v) => {
    if (state.busy) return;
    const result = await state.load((signal) => execute(api, options, v, signal));
    const e = state.error;
    if (e) {
      const byCode: Record<string, string> = {
        version_label_taken: "label",
        file_signature_mismatch: "file",
        unsupported_format: "file",
        payload_too_large: "file",
        effective_period_invalid: "effective_to",
      };
      if (byCode[e.code]) form.setFieldError(byCode[e.code]!, message(e));
      for (const field of e.fields)
        form.setFieldError(
          field.field === "content" ? "file" : field.field,
          field.message || errors[field.code],
        );
      if (
        !["version_invalid_state", "issue_already_resolved", "index_attempts_exhausted"].includes(
          e.code,
        ) &&
        ![403, 404].includes(e.status)
      )
        return;
      notifications.show({
        message: (e.status === 404 ? texts.absent : message(e)) + " · " + (e.requestId ?? ""),
        autoClose: false,
        color: "red",
      });
      if (e.status === 404) void navigate(kind === "resolve" ? routes.issues : routes.regulations);
    } else if (result) notifications.show({ message: result });
    else return;
    close();
    await options.refresh();
  });
  return { form, state, submit, api };
}
export function useDownload() {
  const { api } = useSessionStore();
  const [state] = useState(() => new AsyncResource<void>());
  const download = (doc: string, ver: string) => state.load(() => api.download(doc, ver));
  return { state, download };
}
