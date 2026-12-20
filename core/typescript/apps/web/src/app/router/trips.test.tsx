import { it, expect } from "vitest";
import { screen, renderHook } from "@testing-library/react";
import { createApiClient } from "@idf/api";
import { demo } from "@idf/api/msw/demo";
import { makeSituation } from "@idf/api/msw";
import { server } from "@/shared/testing";
import { routes, label } from "@/shared/config";
import { useRefreshForecast } from "@/features/refresh-forecast";
import { setup } from "./render";
it("FR-03 FR-04 прогноз и версии плана", async () => {
  const { user } = setup(routes.trips, true);
  await user.click(await screen.findByRole("link", { name: /74120/ }));
  expect(await screen.findByText(label("TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED"))).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Обновить прогноз" }));
  expect(
    (await screen.findAllByText(label("FORECAST_AVAILABILITY_PENDING"))).length,
  ).toBeGreaterThan(0);
  await user.click(screen.getByRole("tab", { name: "Версии плана" }));
  expect(await screen.findByRole("button", { name: /Версия 7/ })).toBeVisible();
});
it("FR-03 повторный запрос обновления заблокирован", async () => {
  server.use(...demo());
  const api = createApiClient({
    baseUrl: location.origin,
    getToken: () => undefined,
    onUnauthenticated: () => {},
  });
  let count = 0;
  const { result } = renderHook(() =>
    useRefreshForecast(api, makeSituation().trip_id!, () => {
      count++;
      return Promise.resolve();
    }),
  );
  await Promise.all([result.current.request(), result.current.request()]);
  expect(count).toBe(1);
});
