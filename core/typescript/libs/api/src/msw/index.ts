import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { routes } from "../gen/routes";
import type { V1ErrorResponse } from "../gen/data-contracts";
export function mock(name: keyof typeof routes, resolve: HttpResponseResolver) {
  const [method, path] = routes[name];
  return http[method]("*" + path, resolve);
}
export function failure(
  status: number,
  code: string,
  metadata = {},
  fields: V1ErrorResponse["error"]["details"] = {},
) {
  return HttpResponse.json<V1ErrorResponse>(
    {
      error: { code, message: code, details: { metadata, ...fields } },
      request_id: "demo-request",
    },
    { status },
  );
}
export const error = (name: keyof typeof routes, status: number, code: string, metadata = {}) =>
  mock(name, () => failure(status, code, metadata));
export { HttpResponse };
export { makeSituation, makeSituationCard, makeOperation } from "./situations";
import type { V1Situation, V1GetSituationCardResponse } from "../gen/data-contracts";
export const handlers = {
  situations: {
    list: (situations: V1Situation[]) =>
      mock("ListSituations", () => HttpResponse.json({ situations })),
    card: (value: V1GetSituationCardResponse) =>
      mock("GetSituationCard", () => HttpResponse.json(value)),
  },
  error,
};
