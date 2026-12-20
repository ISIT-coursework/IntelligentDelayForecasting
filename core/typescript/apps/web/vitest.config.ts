import { defineConfig } from "vitest/config";
import paths from "vite-tsconfig-paths";
export default defineConfig({
  plugins: [paths()],
  test: {
    environment: "jsdom",
    testTimeout: 60000,
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["./src/shared/testing/setup.ts"],
  },
});
