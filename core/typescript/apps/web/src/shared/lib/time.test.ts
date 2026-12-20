import { it, expect } from "vitest";
import {
  dayjs,
  toProtoDate,
  fromProtoDate,
  duration,
  percent,
  source,
  windowText,
  number,
  size,
} from "./time";
import { AsyncResource } from "./async-resource";
it("IM-05 дата точки и форматы", () => {
  const utc = "2026-12-19T22:00:00Z";
  expect(source({ utc, time_zone: "Asia/Yekaterinburg" }, "UTC")).toContain("20.12.2026 03:00");
  expect(source({ utc }, "UTC")).toContain("зона точки неизвестна");
  expect(windowText({ start: utc, end: utc }, "UTC")).toContain("22:00");
  expect(fromProtoDate(toProtoDate(dayjs.utc(utc)))?.format("DD.MM.YYYY")).toBe("19.12.2026");
  expect(duration("1.5s")).toBe(1500);
  expect(percent(0.526)).toBe("53\u00a0%");
  expect(number("9007199254740993").replace(/\s/g, "")).toBe("9007199254740993");
  expect(size("1048576")).toBe("1,0 МБ");
});
it("R-05 отмена и сохранение данных при ошибке", async () => {
  const resource = new AsyncResource<number>();
  let resolve!: (n: number) => void;
  const initial = resource.load(
    () =>
      new Promise((r) => {
        resolve = r;
      }),
  );
  await resource.load(() => Promise.resolve(2));
  resolve(1);
  await initial;
  await resource.load(() => Promise.reject(new Error()));
  expect(resource.data).toBe(2);
  expect(resource.status).toBe("error");
});
import { renderHook } from "@testing-library/react";
import { vi } from "vitest";
import { usePolling } from "./polling";
it("P-06 пауза в скрытой вкладке и отсутствие параллельных вызовов", async () => {
  vi.useFakeTimers();
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  let finish!: () => void;
  const fn = vi.fn(
    () =>
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
  );
  const hook = renderHook(() => usePolling(fn, 5000));
  await vi.advanceTimersByTimeAsync(6000);
  expect(fn).not.toHaveBeenCalled();
  hidden.mockReturnValue(false);
  document.dispatchEvent(new Event("visibilitychange"));
  await vi.advanceTimersByTimeAsync(12000);
  expect(fn).toHaveBeenCalledOnce();
  finish();
  await vi.advanceTimersByTimeAsync(5000);
  expect(fn).toHaveBeenCalledTimes(2);
  finish();
  hook.unmount();
  hidden.mockRestore();
});
