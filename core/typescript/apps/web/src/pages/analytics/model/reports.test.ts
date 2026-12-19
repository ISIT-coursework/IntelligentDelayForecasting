import { it, expect } from "vitest";
import { errors } from "@/shared/config";
import { periodError } from "./reports";
it("FR-14 максимум 366 дней включительно", () => {
  expect(periodError("2024-01-01", "2024-12-31")).toBeUndefined();
  expect(periodError("2024-01-01", "2025-01-01")).toBe(errors.period_too_long);
  expect(periodError("2025-01-01", "2024-01-01")).toBe(errors.period_invalid);
});
