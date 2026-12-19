import { configure } from "@testing-library/react";
configure({ asyncUtilTimeout: 45000 });
import * as matchers from "@testing-library/jest-dom/matchers";
import { expect } from "vitest";
expect.extend(matchers);
declare module "vitest" {
  interface Assertion<T> {
    toEqual(expected: T): void;
    toBeVisible(): void;
    toBeInTheDocument(): void;
    toHaveValue(value: unknown): void;
    toHaveFocus(): void;
  }
}
import { afterEach, beforeAll, afterAll, vi } from "vitest";
import { cleanup } from "@testing-library/react";
import { server } from "./server";
const memory = new Map<string, string>();
vi.stubGlobal("localStorage", {
  setItem: (k: string, v: string) => memory.set(k, v),
  getItem: (k: string) => memory.get(k) ?? null,
  removeItem: (k: string) => memory.delete(k),
  clear: () => memory.clear(),
});
window.matchMedia = vi.fn().mockImplementation(() => ({
  matches: false,
  addEventListener: vi.fn(),
  removeEventListener: vi.fn(),
  addListener: vi.fn(),
  removeListener: vi.fn(),
}));
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView = vi.fn();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  cleanup();
  server.resetHandlers();
  localStorage.clear();
  vi.useRealTimers();
});
afterAll(() => server.close());
