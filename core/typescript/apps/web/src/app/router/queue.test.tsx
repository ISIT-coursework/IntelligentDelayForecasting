import { expect, it } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { mock, HttpResponse, makeSituationCard, makeSituation, error } from "@idf/api/msw";
import { setup } from "./render";
import { server } from "@/shared/testing";
import { routes as r, texts, path, label, errors } from "@/shared/config";
import { Forecast } from "@/entities/forecast";
import { renderWithProviders } from "@/shared/testing";
it("U-02 U-04 R-07 очередь и карточка одной клавишей", async () => {
  const { user } = setup(r.situations, true);
  const row = await screen.findByRole("link", { name: /74120/ });
  expect(screen.getAllByText(texts.noRisk).length).toBeGreaterThan(0);
  expect(screen.getAllByText(new RegExp(texts.stale)).length).toBeGreaterThan(0);
  row.focus();
  await user.keyboard("{Enter}");
  expect(await screen.findByText(/Высокий риск задержки · 45/)).toBeVisible();
  expect(screen.getByText("Актуальность данных")).toBeVisible();
  expect(screen.getByText(label("TRIP_ASSESSMENT_STATUS_METHOD_NOT_DEFINED"))).toBeVisible();
});
it("U-10 фильтры из адреса, пустая очередь", async () => {
  const id = makeSituation().recipient!.id!;
  const { router } = setup(r.situations + "?status=SITUATION_STATUS_OPEN&recipient=" + id, true);
  let query: URLSearchParams | undefined;
  server.use(
    mock("ListSituations", ({ request }) => {
      query = new URL(request.url).searchParams;
      return HttpResponse.json({});
    }),
  );
  expect(await screen.findByText(texts.emptyQueue)).toBeVisible();
  expect(query?.get("recipient_id")).toBe(id);
  expect(query?.getAll("statuses")).toEqual(["SITUATION_STATUS_OPEN"]);
  expect(router.state.location.search).toContain(id);
});
it("R-05 карточка без прогноза", async () => {
  setup(path(r.card, makeSituation().id), true);
  server.use(
    mock("GetSituationCard", () => HttpResponse.json(makeSituationCard({ forecast: undefined }))),
  );
  expect((await screen.findAllByText(texts.missing))[0]).toBeVisible();
});
it("IM-04 401 при загрузке очереди", async () => {
  const { router } = setup(r.situations, true);
  server.use(error("ListSituations", 401, "unauthenticated"));
  await waitFor(() => expect(router.state.location.pathname).toBe(r.login));
  expect(new URLSearchParams(router.state.location.search).get("next")).toBe(r.situations);
});
it.each([
  "prediction_service_unavailable",
  "prediction_request_expired",
  "prediction_input_invalid",
  "prediction_rejected_invalid",
  "visit_completed",
  "visit_cancelled",
  "trip_cancelled",
  "no_telemetry",
  "planned_time_passed",
  "no_snapshot_yet",
])("U-09 %s", (code) => {
  renderWithProviders(
    <Forecast
      zone="UTC"
      value={{ reason_code: code, availability: "FORECAST_AVAILABILITY_UNAVAILABLE" }}
    />,
  );
  expect(screen.getByText(errors[code]!)).toBeVisible();
});
it("R-05 при сбое обновления сохраняет список, код запроса и повтор", async () => {
  const { user } = setup(r.situations, true);
  await screen.findByRole("link", { name: /74120/ });
  server.use(error("ListSituations", 502, "bad_gateway"));
  await user.click(screen.getByRole("button", { name: "Обновить" }));
  expect(await screen.findByText(/Не удалось обновить/)).toBeVisible();
  expect(screen.getByText(/demo-request/)).toBeVisible();
  expect(screen.getByRole("link", { name: /74120/ })).toBeVisible();
  expect(screen.getByRole("button", { name: "Повторить" })).toBeVisible();
});
it("U-10 смена фильтра сбрасывает курсор", async () => {
  const { user, router } = setup(r.situations, true);
  const calls: URLSearchParams[] = [];
  server.use(
    mock("ListSituations", ({ request }) => {
      const q = new URL(request.url).searchParams;
      calls.push(q);
      const more = q.has("page.page_token");
      return HttpResponse.json({
        situations: [makeSituation({}, more ? 1 : 0)],
        page: more ? {} : { next_page_token: "next" },
      });
    }),
  );
  await user.click(await screen.findByRole("button", { name: "Показать ещё" }));
  await screen.findByRole("link", { name: /74121/ });
  await router.navigate(r.situations + "?status=SITUATION_STATUS_OPEN");
  await waitFor(() => expect(calls.length).toBe(3));
  expect(calls[1]?.get("page.page_token")).toBe("next");
  expect(calls[2]?.has("page.page_token")).toBe(false);
  expect(screen.queryByRole("link", { name: /74121/ })).toBeNull();
});
it("FR-15 недоступный участок сбрасывается", async () => {
  const { router } = setup(r.trips + "?desk=unknown", true);
  server.use(
    mock("ListTrips", ({ request }) =>
      new URL(request.url).searchParams.has("desk_id")
        ? HttpResponse.json(
            { error: { code: "desk_not_accessible", message: "Участок недоступен" } },
            { status: 403 },
          )
        : HttpResponse.json({}),
    ),
  );
  await waitFor(() => expect(router.state.location.search).toBe(""), { timeout: 45000 });
});
it("FR-15 пропавшая ситуация при запросе рекомендации возвращает в очередь", async () => {
  const { router, user } = setup(path(r.card, makeSituation().id), true);
  server.use(error("CreateRecommendation", 404, "situation_not_found"));
  await user.click(await screen.findByRole("button", { name: "Запросить рекомендацию" }));
  await waitFor(() => expect(router.state.location.pathname).toBe(r.situations), { timeout: 2000 });
});
