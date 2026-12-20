import { makeAutoObservable, observable, runInAction } from "mobx";
import { useEffect, useRef, useState } from "react";
import { asError, type ApiError, type V1PageResponse } from "@idf/api";
type Fetcher<T> = (signal: AbortSignal) => Promise<T>;
export class AsyncResource<T> {
  data?: T;
  error?: ApiError;
  loadedAt?: string;
  status: "idle" | "loading" | "refreshing" | "success" | "error" = "idle";
  controller?: AbortController;
  fetcher?: Fetcher<T>;
  constructor() {
    makeAutoObservable(
      this,
      { data: observable.ref, fetcher: false, controller: false },
      { autoBind: true },
    );
  }
  get busy() {
    return this.status === "refreshing" || this.status === "loading";
  }
  dispose() {
    this.controller?.abort();
  }
  async load(fetcher: Fetcher<T>, reset = false, remember = true) {
    this.dispose();
    if (reset) {
      this.data = undefined;
      this.loadedAt = undefined;
    }
    const control = (this.controller = new AbortController());
    if (remember) this.fetcher = fetcher;
    this.status = this.data === undefined ? "loading" : "refreshing";
    this.error = undefined;
    try {
      const result = await fetcher(control.signal);
      if (control.signal.aborted) return;
      runInAction(() => {
        this.status = "success";
        this.data = result;
        this.loadedAt = new Date().toISOString();
      });
      return result;
    } catch (e) {
      if (!control.signal.aborted)
        runInAction(() => {
          this.error = asError(e);
          this.status = "error";
        });
    }
  }
  async refresh() {
    if (this.fetcher) await this.load(this.fetcher);
  }
}
export function useResource<T>(key: string, fetcher: Fetcher<T>, enabled = true) {
  const [resource] = useState(() => new AsyncResource<T>());
  const current = useRef(fetcher);
  useEffect(() => {
    current.current = fetcher;
  });
  useEffect(() => {
    if (enabled) void resource.load((s) => current.current(s), true);
    return () => resource.dispose();
  }, [resource, key, enabled]);
  return resource;
}
type Cursor = { page?: V1PageResponse };
export class ListPage<T extends Cursor> {
  resource = new AsyncResource<T[]>();
  constructor() {
    makeAutoObservable(this, {}, { autoBind: true });
  }
  get pages() {
    return this.resource.data ?? [];
  }
  get next() {
    return this.pages.at(-1)?.page?.next_page_token;
  }
}
export function useList<T extends Cursor>(
  key: string,
  fetcher: (
    query: { "page.page_size": number; "page.page_token"?: string },
    signal: AbortSignal,
  ) => Promise<T>,
  enabled = true,
) {
  const [list] = useState(() => new ListPage<T>());
  const ref = useRef(fetcher);
  useEffect(() => {
    ref.current = fetcher;
  });
  const resource = list.resource;
  useEffect(() => {
    if (enabled)
      void resource.load(async (s) => {
        const count = Math.max(1, list.pages.length);
        const pages: T[] = [];
        let token: string | undefined;
        do {
          const page = await ref.current({ "page.page_size": 50, "page.page_token": token }, s);
          pages.push(page);
          token = page.page?.next_page_token;
        } while (token && pages.length < count && !s.aborted);
        return pages;
      }, true);
    return () => resource.dispose();
  }, [list, resource, key, enabled]);
  const more = () => {
    const pages = list.pages;
    const token = list.next;
    if (token && !resource.busy)
      void resource.load(
        async (s) => [
          ...pages,
          await ref.current({ "page.page_size": 50, "page.page_token": token }, s),
        ],
        false,
        false,
      );
  };
  return { resource, pages: list.pages, more: list.next ? more : undefined };
}
