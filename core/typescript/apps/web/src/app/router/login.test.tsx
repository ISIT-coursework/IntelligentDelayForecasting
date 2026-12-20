import { it, expect, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { setup } from "./render";
import { error } from "@idf/api/msw";
import { profile } from "@idf/api/msw/demo";
import { server } from "@/shared/testing";
import { routes as r, errors, texts } from "@/shared/config";
import { SessionStore } from "@/entities/session";
it.each([
  ["dispatcher", r.situations],
  ["analyst", r.regulations],
])("IM-04 вход %s и внешний next", async (login, to) => {
  const { user, router } = setup(r.login + "?next=//invalid.example");
  await user.type(await screen.findByLabelText("Логин"), login);
  await user.type(screen.getByLabelText("Пароль"), "test{Enter}");
  await waitFor(() => expect(router.state.location.pathname).toBe(to));
  await screen.findByRole("navigation");
  expect(!!screen.queryByRole("link", { name: "Аналитика" })).toBe(login === "analyst");
});
it.each(["invalid_credentials", "too_many_attempts", "user_disabled"])("IM-04 %s", async (code) => {
  const { user } = setup(r.login);
  server.use(error("Login", 401, code));
  await user.type(await screen.findByLabelText("Логин"), "bad");
  await user.type(screen.getByLabelText("Пароль"), "x{Enter}");
  expect(await screen.findByText(errors[code]!)).toBeVisible();
});
it("FR-15 запрет и выход в другой вкладке", async () => {
  const { router } = setup(r.analytics, true);
  expect(await screen.findByText(texts.denied)).toBeVisible();
  window.dispatchEvent(new StorageEvent("storage", { key: "idf.session" }));
  await waitFor(() => expect(router.state.location.pathname).toBe(r.login));
});
it("IM-04 истечение", () => {
  vi.useFakeTimers();
  const store = new SessionStore();
  store.save({ expires_at: new Date(Date.now() + 1000).toISOString(), user: profile() });
  vi.advanceTimersByTime(1000);
  expect(store.user).toBeUndefined();
  expect(store.expired).toBe(true);
});
it("FR-15 защита раздела аналитики с завершающим слешем", async () => {
  setup(r.analytics + "/", true);
  expect(await screen.findByText(texts.denied)).toBeVisible();
});
