import { V1 as Api } from "../gen/V1";
import type { V1ErrorResponse, V1FieldViolation } from "../gen/data-contracts";

export function uuid7() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  let time = Date.now();
  for (let i = 5; i >= 0; i--) {
    bytes[i] = time % 256;
    time = Math.floor(time / 256);
  }
  bytes[6] = 112 | (bytes[6]! & 15);
  bytes[8] = 128 | (bytes[8]! & 63);
  return Array.from(
    bytes,
    (b, i) => ([4, 6, 8, 10].includes(i) ? "-" : "") + b.toString(16).padStart(2, "0"),
  ).join("");
}
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message = "",
    public fields: V1FieldViolation[] = [],
    public metadata: Record<string, string> = {},
    public requestId?: string,
  ) {
    super(message);
  }
}
export const isApiError = (e: unknown, code?: string): e is ApiError =>
  e instanceof ApiError && (!code || e.code === code);
export const isForbidden = (e: unknown) => isApiError(e) && e.status === 403;
export const isNotFound = (e: unknown) => isApiError(e) && e.status === 404;
export function asError(e: unknown) {
  return isApiError(e) ? e : new ApiError(0, "network_error");
}
export function createApiClient({
  baseUrl,
  getToken,
  onUnauthenticated,
}: {
  baseUrl: string;
  getToken: () => string | undefined;
  onUnauthenticated: () => void;
}) {
  const filenames = new WeakMap<AbortSignal, string>();
  const api = new Api({
    baseUrl,
    customFetch: async (input, init) => {
      const path = new URL(
        input instanceof Request ? input.url : input,
        baseUrl.startsWith("http") ? baseUrl : location.origin,
      ).pathname;
      const timeout =
        init?.method === "POST"
          ? /\/(recommendations|regulation-answers)$/.test(path)
            ? 20000
            : path.endsWith("/versions")
              ? 30000
              : 10000
          : 10000;
      const controller = new AbortController();
      const abort = () => controller.abort();
      const timer = setTimeout(abort, timeout);
      const signal = init?.signal;
      if (signal?.aborted) abort();
      signal?.addEventListener("abort", abort);
      let id = uuid7();
      const token = getToken();
      const headers = new Headers(init?.headers);
      headers.set("X-Request-ID", id);
      if (token) headers.set("Authorization", "Bearer " + token);
      try {
        const response = await fetch(input, {
          ...init,
          headers,
          credentials: "omit",
          signal: controller.signal,
        });
        id = response.headers.get("X-Request-ID") || id;
        if (response.status === 401 && token === getToken()) onUnauthenticated();
        if (response.ok && path.endsWith("/file")) {
          const blob = await response.blob();
          const name =
            response.headers
              .get("Content-Disposition")
              ?.match(/filename\*?=(?:UTF-8''|")?([^";]+)/i)?.[1] ?? "document";
          if (signal) filenames.set(signal, decodeURIComponent(name));
          return new Response(blob, { headers: response.headers });
        }
        const raw = await response.text();
        let body: V1ErrorResponse;
        try {
          body = JSON.parse(raw || "{}") as V1ErrorResponse;
        } catch {
          throw new ApiError(response.status, "bad_gateway", "", [], {}, id);
        }
        if (!response.ok) {
          const err = body?.error;
          const metadata: Record<string, unknown> = { ...err?.details?.metadata };
          throw new ApiError(
            response.status,
            err?.code ?? "bad_gateway",
            err?.message,
            err?.details?.fields,
            Object.fromEntries(Object.entries(metadata).map(([k, v]) => [k, String(v)])),
            body?.request_id || id,
          );
        }
        return new Response(raw || "{}", { headers: response.headers });
      } catch (e) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
        if (isApiError(e)) throw e;
        throw new ApiError(
          0,
          controller.signal.aborted ? "timeout" : "network_error",
          "",
          [],
          {},
          id,
        );
      } finally {
        clearTimeout(timer);
        signal?.removeEventListener("abort", abort);
      }
    },
  });
  return Object.assign(api, {
    async download(doc: string, version: string) {
      const { signal } = new AbortController();
      const blob = await api.downloadRegulationVersionFile(doc, version, {
        format: "blob",
        signal,
      });
      const link = document.createElement("a");
      link.href = URL.createObjectURL(blob);
      link.download = filenames.get(signal) ?? "document";
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    },
  });
}
