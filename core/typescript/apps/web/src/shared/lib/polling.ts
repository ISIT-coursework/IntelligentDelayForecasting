import { useEffect, useRef } from "react";
export function usePolling(
  callback: () => Promise<unknown>,
  interval: number,
  { enabled = true } = {},
) {
  const ref = useRef(callback);
  useEffect(() => {
    ref.current = callback;
  });
  useEffect(() => {
    if (!enabled) return;
    let active = true,
      running = false,
      timer: number;
    function schedule() {
      clearTimeout(timer);
      if (active && !document.hidden) timer = window.setTimeout(() => void tick(), interval);
    }
    async function tick() {
      if (!active || running || document.hidden) return;
      running = true;
      try {
        await ref.current();
      } finally {
        running = false;
        schedule();
      }
    }
    function resume() {
      clearTimeout(timer);
      if (!document.hidden) void tick();
    }
    schedule();
    document.addEventListener("visibilitychange", resume);
    window.addEventListener("focus", resume);
    return () => {
      active = false;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", resume);
      window.removeEventListener("focus", resume);
    };
  }, [interval, enabled]);
}
