import dayjs, { type Dayjs } from "dayjs";
import utc from "dayjs/plugin/utc";
import timezone from "dayjs/plugin/timezone";
import customParseFormat from "dayjs/plugin/customParseFormat";
import "dayjs/locale/ru";
import type { TypeDate, V1SourceTime, V1TimeWindow } from "@idf/api";
dayjs.extend(utc);
dayjs.extend(timezone);
dayjs.extend(customParseFormat);
dayjs.locale("ru");
export { dayjs };
export function toProtoDate(d: Dayjs): TypeDate {
  return { year: d.year(), month: d.month() + 1, day: d.date() };
}
export function fromProtoDate(d?: TypeDate) {
  return d
    ? dayjs
        .utc()
        .year(d.year ?? 0)
        .date(1)
        .month((d.month ?? 1) - 1)
        .date(d.day ?? 1)
        .startOf("day")
    : undefined;
}
export const date = (d?: TypeDate) => fromProtoDate(d)?.format("DD.MM.YYYY") ?? "—";
export const duration = (s: string) =>
  /^-?\d+(\.\d+)?s$/.test(s) ? Number(s.slice(0, -1)) * 1000 : NaN;
export const percent = (n = 0) => Math.round(n * 100) + "\u00a0%";
export const number = (n: number | string = 0) =>
  new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 5 }).format(
    typeof n === "string" ? BigInt(n) : n,
  );
export function size(bytes = "0") {
  const kb = Number(bytes) / 1024;
  return (kb >= 1024 ? kb / 1024 : kb).toFixed(1).replace(".", ",") + (kb >= 1024 ? " МБ" : " КБ");
}
export function stamp(t: string | undefined, zone: string) {
  return t ? dayjs.utc(t).tz(zone).format("DD.MM.YYYY HH:mm") : "—";
}
export function source(t: V1SourceTime | undefined, user: string) {
  return t
    ? stamp(t.utc, t.time_zone || user) + " (" + (t.time_zone || "зона точки неизвестна") + ")"
    : "—";
}
export function windowText(w: V1TimeWindow | undefined, z: string) {
  return w ? stamp(w.start, z) + " — " + stamp(w.end, z) + " (" + z + ")" : "—";
}
