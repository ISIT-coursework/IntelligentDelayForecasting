import { afterAll, afterEach, beforeAll, expect, it, vi } from "vitest";
import { setupServer } from "msw/node";
import { mock, error, HttpResponse } from "../msw";
import { createApiClient } from "./client";
const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  vi.useRealTimers();
});
afterAll(() => server.close());
const expired = vi.fn();
const client = createApiClient({
  baseUrl: "http://localhost",
  getToken: () => "example",
  onUnauthenticated: expired,
});
it("IM-04 заголовки и завершение сеанса", async () => {
  server.use(
    mock("GetCurrentUser", ({ request }) =>
      HttpResponse.json({
        user: {
          login: request.headers.get("Authorization"),
          id: request.headers.get("X-Request-ID"),
        },
      }),
    ),
  );
  const { user } = await client.getCurrentUser();
  expect(user?.login).toBe("Bearer example");
  expect(user?.id).toMatch(/^.{8}-.{4}-7...-[89ab]...-.{12}$/);
  server.use(error("GetCurrentUser", 401, "unauthenticated", { key: "value" }));
  await expect(client.getCurrentUser()).rejects.toMatchObject({
    status: 401,
    metadata: { key: "value" },
    requestId: "demo-request",
  });
  expect(expired).toHaveBeenCalledOnce();
});
it("R-05 прокси и тайм-аут", async () => {
  server.use(mock("GetCurrentUser", () => HttpResponse.text("html", { status: 502 })));
  await expect(client.getCurrentUser()).rejects.toMatchObject({ code: "bad_gateway" });
  vi.useFakeTimers();
  server.use(mock("GetCurrentUser", () => new Promise(() => {})));
  const check = expect(client.getCurrentUser()).rejects.toMatchObject({ code: "timeout" });
  await vi.advanceTimersByTimeAsync(10000);
  await check;
});
