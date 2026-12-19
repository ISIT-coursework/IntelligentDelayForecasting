import { expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { renderWithProviders } from "@/shared/testing";
import { statuses, label } from "@/shared/config";
import { Answer } from "./Answer";
it.each(statuses.AnswerStatus)("U-09 R-06 %s", (status) => {
  const html = "<b>Отправить</b>";
  renderWithProviders(
    <Answer
      value={{ status, answer: html, citations: [{ document_title: "Документ" }] }}
      zone="UTC"
    />,
  );
  expect(screen.getByText(label(status))).toBeVisible();
  expect(!!screen.queryByText(html)).toBe(status === "ANSWER_STATUS_GROUNDED");
  expect(screen.queryByText("Отправить")).toBeNull();
});
it("U-03 фрагмент за одно действие", async () => {
  const { user } = renderWithProviders(
    <Answer
      value={{
        status: "ANSWER_STATUS_SEARCH_ONLY",
        citations: [{ document_title: "Документ", text: "<script>текст</script>" }],
      }}
      zone="UTC"
    />,
  );
  await user.click(screen.getByRole("button", { name: /Документ/ }));
  expect(await screen.findByText("<script>текст</script>")).toBeVisible();
});
