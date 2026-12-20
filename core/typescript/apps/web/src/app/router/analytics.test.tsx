import { it, expect } from "vitest";
import { screen } from "@testing-library/react";
import { error } from "@idf/api/msw";
import { routes, errors } from "@/shared/config";
import { server } from "@/shared/testing";
import { setup } from "./render";
// Загрузка графиков на сетевых дисках не должна входить во время проверки ответа.
await import("@/pages/analytics");
it("FR-14 время данных, отказ ClickHouse и восстановление", async () => {
  const { user } = setup(routes.analytics, true, true);
  expect(await screen.findByText(/Данные на/, {}, { timeout: 45000 })).toBeVisible();
  server.use(
    error("GetPredictionQuality", 503, "dependency_unavailable", { dependency: "clickhouse" }),
  );
  await user.click(screen.getByRole("tab", { name: "Качество прогноза" }));
  expect(await screen.findByText(errors.clickhouse!)).toBeVisible();
  await user.click(screen.getByRole("tab", { name: "Посещения" }));
  expect(await screen.findByText("Последняя операция")).toBeVisible();
});
