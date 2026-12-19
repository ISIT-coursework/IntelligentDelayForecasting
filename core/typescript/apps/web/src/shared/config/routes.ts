export const routes = {
  root: "/",
  login: "/login",
  situations: "/situations",
  card: "/situations/:situationId",
  trips: "/trips",
  trip: "/trips/:tripId",
  operations: "/operations",
  trace: "/decisions/:decisionId",
  regulations: "/regulations",
  document: "/regulations/:documentId",
  issues: "/regulation-issues",
  ask: "/ask",
  analytics: "/analytics",
};
export function path(pattern: string, id?: string) {
  return pattern.replace(/:\w+/, encodeURIComponent(id ?? ""));
}
export const safeNext = (value: string | null) =>
  value?.startsWith("/") && !/^\/[\/\\]|[\r\n\t]/.test(value) ? value : undefined;
