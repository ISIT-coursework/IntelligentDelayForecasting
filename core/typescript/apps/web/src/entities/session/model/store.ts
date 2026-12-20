import { makeAutoObservable, runInAction } from "mobx";
import { createContext, useContext } from "react";
import { asError, type ApiError, type V1LoginResponse } from "@idf/api";
import { client } from "@/shared/api";
const key = "idf.session";
export class SessionStore {
  session?: V1LoginResponse;
  restoring = true;
  expired = false;
  error?: ApiError;
  timer?: number;
  api = client(
    () => this.session?.access_token,
    () => {
      if (this.session) this.clear(true);
    },
  );
  constructor() {
    makeAutoObservable(this, { api: false }, { autoBind: true });
  }
  get user() {
    return this.session?.user;
  }
  get analyst() {
    return this.user?.role === "ROLE_ANALYST";
  }
  get dispatcher() {
    return this.user?.role === "ROLE_DISPATCHER";
  }
  get zone() {
    return this.user?.time_zone || "UTC";
  }
  clear(expired = false) {
    this.dispose();
    this.session = undefined;
    this.restoring = false;
    this.expired = expired;
    this.error = undefined;
    localStorage.removeItem(key);
  }
  dispose() {
    window.clearTimeout(this.timer);
  }
  storage = (event: StorageEvent) => {
    if ((event.key === key || event.key === null) && !event.newValue) this.clear(true);
  };
  save(data: V1LoginResponse) {
    this.dispose();
    this.session = data;
    this.restoring = false;
    this.expired = false;
    this.error = undefined;
    localStorage.setItem(key, JSON.stringify(data));
    this.timer = window.setTimeout(
      () => this.clear(true),
      Date.parse(data.expires_at ?? "") - Date.now(),
    );
  }
  async restore() {
    this.restoring = true;
    let saved: V1LoginResponse;
    try {
      saved = JSON.parse(localStorage.getItem(key) ?? "null") as V1LoginResponse;
    } catch {
      return this.clear();
    }
    if (!saved?.access_token || !(Date.parse(saved.expires_at ?? "") > Date.now()))
      return this.clear(!!saved);
    this.session = saved;
    try {
      const { user } = await this.api.getCurrentUser();
      if (this.session?.access_token === saved.access_token) this.save({ ...saved, user });
    } catch (e) {
      if (this.session)
        runInAction(() => {
          this.error = asError(e);
          this.restoring = false;
        });
    }
  }
  async logout() {
    try {
      await this.api.logout({});
    } catch {
      return;
    } finally {
      this.clear();
    }
  }
}
export const SessionContext = createContext<SessionStore | null>(null);
export function useSessionStore() {
  const store = useContext(SessionContext);
  if (!store) throw Error("Нет контекста");
  return store;
}
