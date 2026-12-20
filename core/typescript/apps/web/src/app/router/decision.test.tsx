import { it, expect, vi } from "vitest";
import { screen, renderHook, within } from "@testing-library/react";
import { mock, makeSituation, HttpResponse, error, failure } from "@idf/api/msw";
import { server } from "@/shared/testing";
import { usePolling } from "@/shared/lib";
import { routes, path, label, describe, statuses, texts } from "@/shared/config";
import { cardInterval } from "@/entities/operation";
import { setup } from "./render";
const route = path(routes.card, makeSituation().id);
it.each(statuses.OperationState)("U-05 %s", (state) => {
  expect(describe(state).detail).toBeTruthy();
  expect(label(state)).not.toBe(state);
});
it("P-06 интервал изменяется после подтверждения", async () => {
  vi.useFakeTimers();
  const fn = vi.fn(() => Promise.resolve());
  const hook = renderHook(
    (done: boolean) =>
      usePolling(
        fn,
        cardInterval([{ state: done ? "OPERATION_STATE_CONFIRMED" : "OPERATION_STATE_PENDING" }]),
      ),
    { initialProps: false },
  );
  await vi.advanceTimersByTimeAsync(5000);
  hook.rerender(true);
  await vi.advanceTimersByTimeAsync(5000);
  expect(fn).toHaveBeenCalledOnce();
});
it("U-05 неизвестный исход и сверка", async () => {
  const { user } = setup(route, true);
  expect(await screen.findByText(describe("OPERATION_STATE_UNKNOWN").detail)).toBeVisible();
  await user.click(screen.getByRole("button", { name: texts.reconcile }));
  expect(await screen.findByText(label("OPERATION_STATE_CONFIRMED"))).toBeVisible();
});
it.each(["plan_version_conflict", "validation_failed", "replayed"])(
  "U-07 U-06 подтверждение %s",
  async (code) => {
    const { user } = setup(route, true);
    server.use(
      code === "plan_version_conflict"
        ? error("RecordDecision", 409, code, { current_plan_version: "8" })
        : mock("RecordDecision", () =>
            code === "replayed"
              ? HttpResponse.json({ replayed: true })
              : failure(
                  400,
                  code,
                  {},
                  {
                    fields: [
                      { field: "rationale", code: "invalid_format", message: "Уточните причину" },
                    ],
                  },
                ),
          ),
    );
    await user.click(await screen.findByRole("button", { name: texts.decision }));
    const modal = within(await screen.findByRole("dialog"));
    await user.type(modal.getByLabelText("Обоснование"), "Проверка");
    await user.click(modal.getByText(texts.review));
    expect(modal.getByText(/74120/)).toBeVisible();
    expect(modal.getByText(label("DECISION_KIND_NO_ACTION"))).toBeVisible();
    await user.click(modal.getByText(texts.save));
    if (code === "plan_version_conflict")
      expect(await modal.findByText(texts.refresh)).toBeVisible();
    else if (code === "replayed") expect(await screen.findByText(texts.replay)).toBeVisible();
    else expect(await modal.findByLabelText("Обоснование")).toHaveValue("Проверка");
  },
);
import { useReconcile } from "@/features/reconcile-operation";
import { SessionContext, SessionStore } from "@/entities/session";
it("FR-12 сверка при ошибке ТМС обновляет карточку", async () => {
  const store = new SessionStore();
  const { result } = renderHook(() => useReconcile(), {
    wrapper: ({ children }) => (
      <SessionContext.Provider value={store}>{children}</SessionContext.Provider>
    ),
  });
  server.use(error("ReconcileTmsOperation", 503, "dependency_unavailable", { dependency: "tms" }));
  const refresh = vi.fn(() => Promise.resolve());
  await result.current.reconcile("demo", refresh);
  expect(refresh).toHaveBeenCalledOnce();
  expect(result.current.state.error?.code).toBe("dependency_unavailable");
});
