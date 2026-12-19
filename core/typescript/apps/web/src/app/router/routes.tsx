import { Navigate, Outlet, useMatches, useRouteError } from "react-router";
import { observer } from "mobx-react-lite";
import { Title, Skeleton } from "@mantine/core";
import { useSessionStore } from "@/entities/session";
import { routes as r, texts } from "@/shared/config";
import { ErrorAlert } from "@/shared/ui";
import { asError } from "@idf/api";
import { WorkspaceLayout } from "../layouts/WorkspaceLayout";
import { menu } from "./menu";
import { RequireAuth } from "@/features/auth-by-login";
const RequireRole = observer(function RequireRole() {
  const store = useSessionStore();
  const matches = useMatches();
  if (
    !store.analyst &&
    (!store.dispatcher ||
      menu.some((m) => m.analyst && matches.some((route) => route.id === m.path)))
  )
    return <Title>{texts.denied}</Title>;
  return <Outlet />;
});
const Start = observer(function Start() {
  return <Navigate replace to={useSessionStore().analyst ? r.regulations : r.situations} />;
});
function Boundary() {
  return <ErrorAlert error={asError(useRouteError())} retry={() => location.reload()} />;
}
export const pages = [
  {
    errorElement: <Boundary />,
    hydrateFallbackElement: <Skeleton height={160} />,
    children: [
      { path: r.login, lazy: () => import("@/pages/login") },
      {
        Component: RequireAuth,
        children: [
          {
            Component: WorkspaceLayout,
            children: [
              {
                Component: RequireRole,
                children: [
                  { index: true, Component: Start },
                  { path: r.analytics, id: r.analytics, lazy: () => import("@/pages/analytics") },
                  { path: r.ask, lazy: () => import("@/pages/ask") },
                  { path: r.issues, id: r.issues, lazy: () => import("@/pages/issues") },
                  { path: r.document, lazy: () => import("@/pages/regulation") },
                  { path: r.regulations, lazy: () => import("@/pages/regulations") },
                  { path: r.trace, lazy: () => import("@/pages/trace") },
                  { path: r.operations, lazy: () => import("@/pages/operations") },
                  { path: r.trip, lazy: () => import("@/pages/trip") },
                  { path: r.trips, lazy: () => import("@/pages/trips") },
                  { path: r.card, lazy: () => import("@/pages/situation-card") },
                  { path: r.situations, lazy: () => import("@/pages/situations") },
                  { path: "*", element: <Title>{texts.absent}</Title> },
                ],
              },
            ],
          },
        ],
      },
    ],
  },
];
