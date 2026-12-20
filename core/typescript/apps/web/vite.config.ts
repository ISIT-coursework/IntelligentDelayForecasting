import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import paths from "vite-tsconfig-paths";
const target = process.env.IDF_DEV_API_TARGET ?? "http://localhost:8080";
export default defineConfig(({ command }) => ({
  plugins: [react(), paths()],
  publicDir: command === "build" ? false : "public",
  server: { port: 3000, strictPort: true, proxy: { "/v1": target, "/swagger": target } },
}));
