import { createApiClient } from "@idf/api";
import { env } from "@/shared/config";
export const client = (getToken: () => string | undefined, onUnauthenticated: () => void) =>
  createApiClient({ baseUrl: env.baseUrl || location.origin, getToken, onUnauthenticated });
