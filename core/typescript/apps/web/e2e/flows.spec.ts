import { test, expect, type Page, type Locator } from "@playwright/test";
async function tabTo(page: Page, target: Locator) {
  await expect(target).toBeVisible();
  for (let n = 0; n < 100; n++) {
    if (await target.evaluate((node) => node === document.activeElement)) {
      await expect(target).toHaveCSS("outline-style", "solid");
      return;
    }
    await page.keyboard.press("Tab");
  }
  throw Error("Не удалось перейти с клавиатуры к " + target.toString());
}
async function activate(page: Page, locator: Locator) {
  await tabTo(page, locator);
  await page.keyboard.press("Enter");
}
async function login(page: Page, user: string) {
  await page.goto("/");
  await tabTo(page, page.getByLabel("Логин"));
  await page.keyboard.type(user);
  await page.keyboard.press("Tab");
  await page.keyboard.type("demo");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("navigation")).toBeVisible();
}
const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
test("U-08 Диспетчер проходит сценарий с клавиатуры", async ({ page }) => {
  await login(page, "dispatcher");
  await activate(page, page.getByRole("link", { name: /74120/ }));
  await activate(page, button(page, "Запросить рекомендацию"));
  const link = page.getByRole("button", { name: /Пункт 4.2/ }).first();
  await activate(page, link);
  await expect(page.getByText(/Подтверждённое время укажите/)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(link).toBeFocused();
  await activate(page, button(page, "Принять решение"));
  const dialog = page.getByRole("dialog");
  await tabTo(page, dialog.getByLabel("Обоснование"));
  await page.keyboard.insertText("Время подтверждено получателем");
  await activate(page, button(page, "К подтверждению"));
  await expect(dialog.getByText(/74120/)).toBeVisible();
  await activate(page, button(page, "Отправить"));
  await expect(dialog).toBeHidden();
  await expect(button(page, "Принять решение")).toBeFocused();
  await expect(page.getByText("Время подтверждено получателем")).toBeVisible();
  await activate(page, button(page, "Сверить с ТМС"));
  await expect(page.getByText("Исполнена", { exact: true })).toBeVisible();
  await activate(page, page.getByRole("link", { name: "Трассировка решения" }).first());
  await expect(page.getByText("Журнал аудита")).toBeVisible();
});
test("FR-06 Аналитик загружает, публикует и скачивает версию", async ({ page }) => {
  await login(page, "analyst");
  await activate(page, page.getByRole("link", { name: /Порядок приёмки.*РЦ Север/ }));
  await activate(page, button(page, "Загрузить версию"));
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Метка").fill("Контрольная версия");
  await dialog.getByLabel("Действует с").fill("2036-01-01");
  await dialog.locator("input[type=file]").setInputFiles({
    name: "control.md",
    mimeType: "text/markdown",
    buffer: Buffer.from("Контрольный текст"),
  });
  await activate(page, button(page, "Загрузить"));
  const version = page.locator('[id^="version-"]').filter({ hasText: "Контрольная версия" });
  await expect(version.getByText("Готова к публикации")).toBeVisible({ timeout: 25000 });
  await activate(page, version.getByRole("button", { name: "Опубликовать" }));
  await activate(page, button(page, "Подтвердить"));
  await expect(version.getByText("Опубликована")).toBeVisible();
  const downloading = page.waitForEvent("download");
  await activate(page, version.getByRole("button", { name: "Скачать оригинал" }));
  expect((await downloading).suggestedFilename()).toBe("control.md");
});
test("U-08 Все разделы аналитика доступны клавиатурой", async ({ page }) => {
  await login(page, "analyst");
  for (const [heading, control] of [
    ["Проблемы регламентов", "Отметить решённой"],
    ["Аналитика", "Качество прогноза"],
    ["Ситуации", "Приоритет"],
    ["Рейсы", "Заказчик"],
    ["Операции ТМС", "Следующая попытка"],
    ["Вопрос по регламентам", "Получить ответ"],
  ] as const) {
    await activate(page, page.getByRole("link", { name: heading, exact: true }));
    await expect(page.getByText(control, { exact: true }).first()).toBeVisible();
    if (heading === "Аналитика") {
      await tabTo(page, page.getByRole("tab", { name: "Задержки" }));
      await page.keyboard.press("ArrowRight");
      await expect(page.getByText("Калибровка прогноза")).toBeVisible();
    }
    if (heading === "Рейсы") {
      await activate(page, page.getByRole("link", { name: /74120/ }));
      await expect(page.getByRole("heading", { name: "Общая оценка рейса" })).toBeVisible();
    }
  }
});
test("U-10 фильтры очереди сохраняются после перезагрузки", async ({ page }) => {
  await login(page, "dispatcher");
  const recipient = page.getByRole("combobox", { name: "Получатель", exact: true });
  await recipient.click();
  await page.getByRole("option", { name: /РЦ Север/ }).click();
  await expect(page).toHaveURL(/recipient=/);
  await expect(page.getByRole("link", { name: /74121/ })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("link", { name: /74120/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /74121/ })).toHaveCount(0);
});
test("FR-10 изменение плана с подтверждением", async ({ page }) => {
  await login(page, "dispatcher");
  await page.getByRole("link", { name: /74131/ }).click();
  await button(page, "Принять решение").click();
  await page.getByLabel("Вид решения").selectOption({ label: "Изменить план" });
  await page.getByLabel("Отменить посещение").last().check();
  await page.getByLabel("Обоснование").fill("Отмена получателем");
  await button(page, "К подтверждению").click();
  await expect(page.getByText(/Отмена посещения/)).toBeVisible();
  await button(page, "Отправить").click();
  await expect(page.getByText("Принята ТМС", { exact: true })).toBeVisible();
});
test("FR-07 Вопрос и поиск с выбором получателя", async ({ page }) => {
  await login(page, "dispatcher");
  await page.getByRole("link", { name: "Вопрос по регламентам" }).click();
  for (const search of [false, true]) {
    if (search) await page.getByRole("tab", { name: "Поиск" }).click();
    await page.getByRole("combobox", { name: "Получатель" }).click();
    await page.getByRole("option", { name: /РЦ Север/ }).click();
    await page
      .getByRole("textbox", { name: search ? "Запрос" : "Вопрос", exact: true })
      .fill("Порядок приёмки");
    await button(page, search ? "Найти" : "Получить ответ").click();
    await expect(
      page.getByText(search ? /Подтверждённое время укажите/ : /Время приёмки согласуется/),
    ).toBeVisible();
  }
});
