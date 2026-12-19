import { defineConfig } from "@playwright/test";
const baseURL = "http://127.0.0.1:43167";
export default defineConfig({
  testDir: "./e2e",
  use: {
    baseURL,
    locale: "ru-RU",
    timezoneId: "Europe/Moscow",
    viewport: { width: 1440, height: 960 },
  },
  workers: 1,
  timeout: 60000,
  expect: { timeout: 10000 },
  webServer: {
    command: "node ../../node_modules/vite/bin/vite.js --host 127.0.0.1 --port 43167",
    env: { VITE_API_MOCKS: "true" },
    port: 43167,
    timeout: 120000,
  },
});
