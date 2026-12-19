import { useSessionStore } from "@/entities/session";
import { dayjs, useFilters, useResource, useList } from "@/shared/lib";
import { errors } from "@/shared/config";
export function periodError(from: string, to: string) {
  const a = dayjs.utc(from, "YYYY-MM-DD", true),
    b = dayjs.utc(to, "YYYY-MM-DD", true);
  if (!a.isValid() || !b.isValid()) return errors.invalid_format;
  if (a.isAfter(b)) return errors.period_invalid;
  if (b.diff(a, "day") >= 366) return errors.period_too_long;
}
export function useReports() {
  const s = useSessionStore(),
    f = useFilters(),
    tab = f.read("tab") ?? "overview";
  const from = f.read("from") ?? dayjs.utc().subtract(29, "day").format("YYYY-MM-DD"),
    to = f.read("to") ?? dayjs.utc().format("YYYY-MM-DD");
  const a = dayjs.utc(from),
    b = dayjs.utc(to),
    error = periodError(from, to);
  const query = {
    "period.from.year": a.year(),
    "period.from.month": a.month() + 1,
    "period.from.day": a.date(),
    "period.to.year": b.year(),
    "period.to.month": b.month() + 1,
    "period.to.day": b.date(),
    recipient_id: f.read("recipient"),
    desk_id: f.read("desk"),
  };
  const overview = useResource(
    f.key,
    (signal) => s.api.getDelayOverview(query, { signal }),
    !error && tab === "overview",
  );
  const quality = useResource(
    f.key,
    (signal) =>
      s.api.getPredictionQuality(
        {
          ...query,
          model_version: f.read("model"),
          threshold: Number(f.read("threshold")) || undefined,
        },
        { signal },
      ),
    !error && tab === "quality",
  );
  const records = useList(
    f.key,
    (page, signal) => s.api.listVisitRecords({ ...query, ...page }, { signal }),
    !error && tab === "records",
  );
  const resource = tab === "quality" ? quality : tab === "records" ? records.resource : overview;
  const replica =
    tab === "quality"
      ? quality.data?.replica
      : tab === "records"
        ? records.pages.at(-1)?.replica
        : overview.data?.replica;
  return {
    s,
    f,
    from,
    to,
    tab,
    error,
    resource,
    replica,
    overview: overview.data?.overview,
    quality: quality.data,
    items: records.pages.flatMap((p) => p.records ?? []),
    more: tab === "records" ? records.more : undefined,
  };
}
