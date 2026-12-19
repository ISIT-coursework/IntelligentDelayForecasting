import { expect, it } from "vitest";
import { routes } from "../gen/routes";
it("IF-01 маршруты Swagger уникальны", () => {
  const entries = Object.values(routes).map((pair) => pair.join(" "));
  expect(new Set(entries).size).toBe(entries.length);
});
