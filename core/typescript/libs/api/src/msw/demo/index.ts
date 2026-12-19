import { analytics } from "./analytics";
import { advisory } from "./advisory";
import { regulations } from "./regulations";
import { decisions } from "./decisions";
import { tripHandlers } from "./trips";
import { fleet, recipients, priorities } from "../situations";
import { mock, failure, HttpResponse } from "..";
import type { V1User, V1LoginRequest, V1LoginResponse } from "../../gen/data-contracts";
export const desk = { id: "01936000-0000-7000-8000-000000000001", name: "Центральный" };
export function profile(analyst = false): V1User {
  return {
    display_name: analyst ? "Анна Соколова" : "Иван Орлов",
    role: analyst ? "ROLE_ANALYST" : "ROLE_DISPATCHER",
    desks: analyst ? [] : [desk],
    time_zone: "Europe/Moscow",
  };
}
export const analystRequest = (request: Request) =>
  request.headers.get("Authorization")?.endsWith("_analyst");
export function demo() {
  const cards = fleet();
  return [
    ...decisions(cards),
    ...regulations(analystRequest),
    ...advisory(cards),
    ...analytics(cards),
    ...tripHandlers(cards),
    mock("ListRecipients", ({ request }) => {
      const query = new URL(request.url).searchParams.get("query")?.toLowerCase() ?? "";
      return HttpResponse.json({
        recipients: recipients.filter((r) => (r.name + r.code!).toLowerCase().includes(query)),
      });
    }),
    mock("ListSituations", ({ request }) => {
      const q = new URL(request.url).searchParams;
      const states = q.getAll("statuses");
      return HttpResponse.json({
        situations: cards
          .map((c) => c.situation!)
          .filter(
            (s) =>
              (states.length
                ? states.includes(s.status!)
                : s.status !== "SITUATION_STATUS_CLOSED") &&
              (!q.get("recipient_id") || s.recipient?.id === q.get("recipient_id")) &&
              (!q.get("trip_id") || s.trip_id === q.get("trip_id")) &&
              priorities.indexOf(s.priority_level!) >=
                priorities.findIndex((x) => x === q.get("min_priority")),
          ),
      });
    }),
    mock("GetSituationCard", ({ params }) => {
      const card = cards.find((c) => c.situation?.id === params.situation_id);
      return card ? HttpResponse.json(card) : failure(404, "situation_not_found");
    }),
    mock("Login", async ({ request }) => {
      const { login } = (await request.json()) as V1LoginRequest;
      if (!/^(dispatcher|analyst)/.test(login)) return failure(401, "invalid_credentials");
      const analyst = login.startsWith("analyst");
      return HttpResponse.json<V1LoginResponse>({
        access_token: "idfs_demo_" + (analyst ? "analyst" : "dispatcher"),
        expires_at: new Date(Date.now() + 43200000).toISOString(),
        user: profile(analyst),
      });
    }),
    mock("GetCurrentUser", ({ request }) =>
      HttpResponse.json({ user: profile(analystRequest(request)) }),
    ),
    mock("Logout", () => HttpResponse.json({})),
  ];
}
