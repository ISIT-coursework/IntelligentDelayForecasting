import { Navigate, useLocation, Outlet } from "react-router";
import { observer } from "mobx-react-lite";
import { routes as r } from "@/shared/config";
import { useSessionStore } from "@/entities/session";
export const RequireAuth = observer(function RequireAuth() {
  const store = useSessionStore();
  const here = useLocation();
  if (!store.user)
    return (
      <Navigate replace to={r.login + "?next=" + encodeURIComponent(here.pathname + here.search)} />
    );
  return <Outlet />;
});
