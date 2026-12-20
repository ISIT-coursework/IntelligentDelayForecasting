import { mock, failure, HttpResponse } from "..";
import type {
  V1Document,
  V1VersionStatus,
  V1DocumentVersion,
  V1CreateDocumentRequest,
  RegulationServiceUploadVersionBody,
  V1RegulationIssue,
  RegulationServiceResolveIssueBody,
  RegulationServiceRejectVersionBody,
  TypeDate,
} from "../../gen/data-contracts";
import { uuid7 } from "../../http/client";
import { id, now, recipients } from "../situations";
const time = (d?: TypeDate) => (d ? Date.UTC(d.year!, d.month! - 1, d.day) : Infinity);
export function regulations(analyst: (r: Request) => boolean | undefined) {
  const actor = { display_name: "Анна Соколова" };
  const docs: V1Document[] = recipients.map((recipient, i) => ({
    id: id(1100 + i),
    recipient,
    title: "Порядок приёмки · " + recipient.name,
    document_type: "Инструкция",
    updated_at: now(-60),
  }));
  const states: V1VersionStatus[] = [
    "VERSION_STATUS_PUBLISHED",
    "VERSION_STATUS_INDEXED",
    "VERSION_STATUS_INDEX_FAILED",
    "VERSION_STATUS_REJECTED",
    "VERSION_STATUS_WITHDRAWN",
    "VERSION_STATUS_UPLOADED",
    "VERSION_STATUS_INDEXING",
  ];
  const versions: V1DocumentVersion[] = docs.flatMap((d, i) =>
    states.slice(0, i === 0 ? 7 : 1).map((status, j) => ({
      id: id(1200 + i * 10 + j),
      document_id: d.id,
      number: j + 1,
      label: "Редакция " + (j + 1),
      status,
      effective_from: { year: 2025 + j, month: 1, day: 1 },
      file: { file_name: "приёмка.md", size_bytes: "123", format: "DOCUMENT_FORMAT_MARKDOWN" },
      index: {
        attempt: 1,
        page_count: 1,
        chunk_count: 3,
        error_message: j === 2 ? "Не удалось извлечь текст" : undefined,
      },
      published_at: j ? undefined : now(-120),
      published_by: j ? undefined : actor,
    })),
  );
  const files = new Map<string, Blob>();
  const issues: V1RegulationIssue[] = [
    {
      id: id(1300),
      status: "ISSUE_STATUS_OPEN",
      kind: "ISSUE_KIND_CONFLICTING_SOURCES",
      recipient: recipients[0],
      version_ids: [id(1200), id(1201)],
      document_by_version: { [id(1200)]: id(1100), [id(1201)]: id(1100) },
      description: "Разные требования к сроку уведомления",
      detected_at: now(-10),
    },
  ];
  const find = (key: unknown) => versions.find((v) => v.id === key)!;
  const indexing = new Set<string>();
  return [
    mock("ListRegulationDocuments", ({ request }) => {
      const q = new URL(request.url).searchParams;
      return HttpResponse.json({
        documents: docs
          .filter(
            (d) =>
              (analyst(request) ||
                versions.some(
                  (v) => v.document_id === d.id && v.status === "VERSION_STATUS_PUBLISHED",
                )) &&
              (!q.get("recipient_id") || q.get("recipient_id") === d.recipient?.id) &&
              d.title?.toLowerCase().includes(q.get("title_query")?.toLowerCase() ?? "") &&
              d.document_type?.includes(q.get("document_type") ?? ""),
          )
          .map((d) => {
            const own = versions.filter((v) => v.document_id === d.id);
            return {
              ...d,
              published_versions: own.filter((v) => v.status === "VERSION_STATUS_PUBLISHED").length,
              draft_versions: own.filter(
                (v) => !v.closed_at && v.status !== "VERSION_STATUS_PUBLISHED",
              ).length,
            };
          }),
      });
    }),
    mock("CreateRegulationDocument", async ({ request }) => {
      const b = (await request.json()) as V1CreateDocumentRequest;
      const document = {
        id: uuid7(),
        title: b.title,
        recipient: recipients.find((r) => r.id === b.recipient_id),
        document_type: b.document_type,
        scope_description: b.scope_description,
        updated_at: now(),
      };
      docs.unshift(document);
      return HttpResponse.json({ document });
    }),
    mock("GetRegulationDocument", ({ params }) => {
      const document = docs.find((d) => d.id === params.document_id);
      return document ? HttpResponse.json({ document }) : failure(404, "document_not_found");
    }),
    mock("ListRegulationVersions", ({ params, request }) => {
      const list = versions.filter(
        (v) =>
          v.document_id === params.document_id &&
          (analyst(request) || v.status === "VERSION_STATUS_PUBLISHED"),
      );
      const response = HttpResponse.json({ versions: list });
      for (const v of list) {
        if (v.status === "VERSION_STATUS_UPLOADED") v.status = "VERSION_STATUS_INDEXING";
        else if (v.status === "VERSION_STATUS_INDEXING" || indexing.has(v.id!)) {
          v.status = "VERSION_STATUS_INDEXED";
          indexing.delete(v.id!);
        }
      }
      return response;
    }),
    mock("UploadRegulationVersion", async ({ request, params }) => {
      const b = (await request.json()) as RegulationServiceUploadVersionBody;
      const own = versions.filter((v) => v.document_id === params.document_id);
      if (own.some((v) => v.label === b.label)) return failure(409, "version_label_taken");
      const blob = new Blob([Uint8Array.from(atob(b.content), (c) => c.charCodeAt(0))]);
      const version: V1DocumentVersion = {
        id: uuid7(),
        document_id: String(params.document_id),
        label: b.label,
        number: own.length + 1,
        notes: b.notes,
        effective_from: b.effective_from,
        effective_to: b.effective_to,
        file: { file_name: b.file_name, format: b.format, size_bytes: String(blob.size) },
        status: "VERSION_STATUS_INDEXING",
        index: { attempt: 1 },
      };
      files.set(version.id!, blob);
      versions.unshift(version);
      return HttpResponse.json({ version });
    }),
    mock("DownloadRegulationVersionFile", ({ params }) => {
      const v = find(params.version_id);
      return new HttpResponse(
        files.get(v.id!) ?? "При изменении окна согласуйте время с получателем.",
        {
          headers: {
            "Content-Disposition":
              "attachment; filename*=UTF-8''" + encodeURIComponent(v.file!.file_name!),
          },
        },
      );
    }),
    mock("PublishRegulationVersion", ({ params }) => {
      const version = find(params.version_id);
      const overlaps = versions.filter(
        (v) =>
          v.document_id === version.document_id &&
          v.status === "VERSION_STATUS_PUBLISHED" &&
          time(v.effective_from) <= time(version.effective_to) &&
          time(version.effective_from) <= time(v.effective_to),
      );
      const previous = overlaps[0];
      if (previous) {
        if (
          previous.effective_to ||
          overlaps.length > 1 ||
          time(previous.effective_from) >= time(version.effective_from)
        )
          return failure(409, "effective_period_overlap", { conflicting_version_id: previous.id });
        const day = new Date(time(version.effective_from) - 86400000);
        previous.effective_to = {
          year: day.getUTCFullYear(),
          month: day.getUTCMonth() + 1,
          day: day.getUTCDate(),
        };
      }
      version.status = "VERSION_STATUS_PUBLISHED";
      version.published_at = now();
      version.published_by = actor;
      return HttpResponse.json({ version, closed_previous: previous });
    }),
    ...(["RejectRegulationVersion", "WithdrawRegulationVersion"] as const).map((name) =>
      mock(name, async ({ params, request }) => {
        const version = find(params.version_id);
        version.status =
          name === "RejectRegulationVersion"
            ? "VERSION_STATUS_REJECTED"
            : "VERSION_STATUS_WITHDRAWN";
        version.closed_at = now();
        version.closed_by = actor;
        version.close_reason = (
          (await request.json()) as RegulationServiceRejectVersionBody
        ).reason;
        return HttpResponse.json({ version });
      }),
    ),
    mock("RetryRegulationIndexing", ({ params }) => {
      const version = find(params.version_id);
      version.status = "VERSION_STATUS_INDEXING";
      version.index = { attempt: (version.index?.attempt ?? 0) + 1 };
      return HttpResponse.json({ version });
    }),
    mock("ListRegulationIssues", ({ request }) => {
      const q = new URL(request.url).searchParams;
      return HttpResponse.json({
        issues: issues.filter(
          (i) =>
            q.getAll("statuses").includes(i.status!) &&
            (!q.has("recipient_id") || i.recipient?.id === q.get("recipient_id")),
        ),
      });
    }),
    mock("ResolveRegulationIssue", async ({ params, request }) => {
      const issue = issues.find((i) => i.id === params.issue_id)!;
      issue.status = "ISSUE_STATUS_RESOLVED";
      issue.resolution = ((await request.json()) as RegulationServiceResolveIssueBody).resolution;
      return HttpResponse.json({ issue });
    }),
  ];
}
