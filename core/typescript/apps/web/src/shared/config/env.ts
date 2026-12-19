export const env = {
  baseUrl: String(import.meta.env.VITE_API_BASE_URL ?? ""),
  version: String(import.meta.env.VITE_BUILD_VERSION ?? "dev"),
  commit: String(import.meta.env.VITE_BUILD_COMMIT ?? "dev"),
  mock: import.meta.env.DEV && import.meta.env.VITE_API_MOCKS === "true",
};
export async function startMocks() {
  if (import.meta.env.DEV && env.mock) {
    const [{ setupWorker }, { demo }] = await Promise.all([
      import("msw/browser"),
      import("@idf/api/msw/demo"),
    ]);
    await setupWorker(...demo()).start({ quiet: true });
  }
}
