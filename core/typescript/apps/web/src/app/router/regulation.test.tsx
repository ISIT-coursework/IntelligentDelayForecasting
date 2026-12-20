import { it, expect } from "vitest";
import { screen, within } from "@testing-library/react";
import { error } from "@idf/api/msw";
import { server } from "@/shared/testing";
import { statuses, label, routes, errors } from "@/shared/config";
import { allowed, titles, fileError } from "@/features/regulation-actions";
import { setup } from "./render";
it("FR-06 действия версий и пересечение периодов", async () => {
  const { user } = setup(routes.regulations, true, true);
  await user.click(await screen.findByRole("link", { name: /РЦ Север/ }));
  await screen.findByText(label("VERSION_STATUS_INDEX_FAILED"));
  for (const state of statuses.VersionStatus) {
    const block = within(screen.getByText(label(state)).closest('[id^="version-"]') as HTMLElement);
    for (const k of ["publish", "reject", "retry", "withdraw"] as const)
      expect(!!block.queryByRole("button", { name: titles[k] })).toBe(allowed(state).includes(k));
  }
  server.use(
    error("PublishRegulationVersion", 409, "effective_period_overlap", {
      conflicting_version_id: "a",
    }),
  );
  await user.click(screen.getByRole("button", { name: titles.publish }));
  await user.click(await screen.findByRole("button", { name: "Подтвердить" }));
  expect(await screen.findByText(errors.effective_period_overlap!)).toBeVisible();
});
it("FR-15 диспетчер читает только публикации", async () => {
  const { user } = setup(routes.regulations, true);
  await user.click(await screen.findByRole("link", { name: /РЦ Север/ }));
  await screen.findByText(label("VERSION_STATUS_PUBLISHED"));
  for (const name of Object.values(titles))
    expect(screen.queryByRole("button", { name })).toBeNull();
});
it("IF-08 ограничения файла", () => {
  expect(fileError(new File(["x"], "a.exe"))).toBe(errors.unsupported_format);
  expect(fileError(new File(["x"], "a.MD"))).toBeNull();
  expect(fileError(new File([new Uint8Array(10485761)], "a.pdf"))).toBe(errors.payload_too_large);
});
