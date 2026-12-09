/** Operation owners choose cadence/terminal states; this owns scheduling. */
export function pollVisible(task: (signal: AbortSignal) => Promise<unknown>, intervalMs: number) {
  const controller = new AbortController();
  let inFlight = false;
  const tick = () => {
    if (controller.signal.aborted || inFlight || document.visibilityState === "hidden" || navigator.onLine === false) return;
    inFlight = true;
    void task(controller.signal).catch(() => undefined).finally(() => { inFlight = false; });
  };
  const timer = window.setInterval(tick, intervalMs);
  window.addEventListener("online", tick);
  document.addEventListener("visibilitychange", tick);
  return () => {
    controller.abort();
    window.clearInterval(timer);
    window.removeEventListener("online", tick);
    document.removeEventListener("visibilitychange", tick);
  };
}
