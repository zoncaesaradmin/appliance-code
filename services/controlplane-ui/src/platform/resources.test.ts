import { afterEach, expect, it, vi } from "vitest";
import { ResourceClient } from "./resources";

const clients: ResourceClient[] = [];
const client = () => { const value = new ResourceClient(); clients.push(value); return value; };
const deferred = <T,>() => { let resolve!: (value: T) => void; let reject!: (reason: Error) => void; const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; };
afterEach(() => { clients.splice(0).forEach((cache) => cache.dispose()); vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

it("deduplicates shared reads and retains data during targeted reconciliation", async () => {
  const cache = client(), next = deferred<string>();
  const load = vi.fn().mockResolvedValueOnce("saved").mockReturnValueOnce(next.promise);
  const entry = cache.entry(["provider", "tools", "one"], load);
  const detachA = cache.subscribe(entry, vi.fn()), detachB = cache.subscribe(entry, vi.fn());
  await cache.read(entry);
  expect(load).toHaveBeenCalledTimes(1);
  const refresh = cache.read(entry, true);
  expect(entry.snapshot).toMatchObject({ data: "saved", loading: false, refreshing: true });
  detachA();
  await Promise.resolve();
  expect(load.mock.calls[1][0].aborted).toBe(false);
  next.resolve("latest"); await refresh;
  expect(entry.snapshot.data).toBe("latest");
  detachB();
});

it("never lets an older GET overwrite an acknowledged mutation result", async () => {
  const cache = client(), old = deferred<string>();
  const load = vi.fn().mockResolvedValueOnce("initial").mockReturnValueOnce(old.promise);
  const entry = cache.entry(["tool"], load);
  cache.subscribe(entry, vi.fn()); await cache.read(entry);
  const reading = cache.read(entry, true);
  await Promise.resolve();
  cache.update(entry, () => "mutated");
  old.resolve("obsolete"); await reading;
  expect(entry.snapshot.data).toBe("mutated");
  expect(load).toHaveBeenCalledTimes(2);
});

it("invalidation during an old read waits for one new authoritative read", async () => {
  const cache = client(), old = deferred<string>(), latest = deferred<string>();
  const load = vi.fn().mockReturnValueOnce(old.promise).mockReturnValueOnce(latest.promise);
  const entry = cache.entry(["offerings", "one"], load);
  cache.subscribe(entry, vi.fn());
  await Promise.resolve();
  const refresh = cache.invalidate([["offerings", "one"]]);
  old.resolve("obsolete");
  await vi.waitFor(() => expect(load).toHaveBeenCalledTimes(2));
  expect(entry.snapshot.data).toBeUndefined();
  latest.resolve("enabled"); await refresh;
  expect(entry.snapshot.data).toBe("enabled");
  expect(load).toHaveBeenCalledTimes(2);
});

it("keeps an unrelated card fresh and defers inactive invalidations", async () => {
  const cache = client(), offeringLoad = vi.fn().mockResolvedValue("offerings"), toolsLoad = vi.fn().mockResolvedValue("tools");
  const offerings = cache.entry(["provider", "offerings", "one"], offeringLoad);
  const tools = cache.entry(["provider", "tools", "one"], toolsLoad);
  const detach = cache.subscribe(offerings, vi.fn()); cache.subscribe(tools, vi.fn());
  await Promise.all([cache.read(offerings), cache.read(tools)]);
  detach(); await Promise.resolve();
  await cache.invalidate([["provider", "offerings", "one"]]);
  expect(offeringLoad).toHaveBeenCalledTimes(1); expect(toolsLoad).toHaveBeenCalledTimes(1);
  cache.subscribe(offerings, vi.fn()); await cache.read(offerings);
  expect(offeringLoad).toHaveBeenCalledTimes(2); expect(toolsLoad).toHaveBeenCalledTimes(1);
});

it("retains previous data after a read error without retrying indefinitely", async () => {
  const cache = client(), load = vi.fn().mockResolvedValueOnce("known").mockRejectedValue(new Error("offline"));
  const entry = cache.entry(["one"], load);
  cache.subscribe(entry, vi.fn()); await cache.read(entry);
  await cache.read(entry, true);
  expect(entry.snapshot).toMatchObject({ data: "known", loading: false, refreshing: false, error: "offline" });
  expect(load).toHaveBeenCalledTimes(2);
});

it("coalesces resume events and performs no idle polling", async () => {
  vi.useFakeTimers();
  const cache = client(), load = vi.fn().mockResolvedValue("value");
  const detach = cache.attach();
  const entry = cache.entry(["one"], load);
  cache.subscribe(entry, vi.fn()); await cache.read(entry);
  await vi.advanceTimersByTimeAsync(31_000);
  expect(load).toHaveBeenCalledTimes(1);
  window.dispatchEvent(new Event("focus")); window.dispatchEvent(new Event("online")); document.dispatchEvent(new Event("visibilitychange"));
  await cache.read(entry);
  expect(load).toHaveBeenCalledTimes(2);
  detach();
});

it("does not reuse data or late results between independent session scopes", async () => {
  const first = client(), second = client(), late = deferred<string>();
  const old = first.entry(["profile"], () => late.promise), fresh = second.entry(["profile"], async () => "other user");
  first.subscribe(old, vi.fn()); second.subscribe(fresh, vi.fn());
  first.dispose(); late.resolve("old private profile"); await second.read(fresh);
  expect(fresh.snapshot.data).toBe("other user"); expect(old.snapshot.data).toBeUndefined();
});

it("limits parallel reads and aborts detached queued requests without executing them", async () => {
  const cache = client(), first = deferred<string>(), load = vi.fn(() => first.promise);
  const entries = Array.from({ length: 6 }, (_, index) => cache.entry(["entry", index], load));
  const detach = entries.map((entry) => cache.subscribe(entry, vi.fn()));
  await Promise.resolve(); expect(load).toHaveBeenCalledTimes(4);
  detach[5](); await Promise.resolve(); first.resolve("result");
  await Promise.all(entries.map((entry) => entry.flight));
  expect(load).toHaveBeenCalledTimes(5);
});

it("bounds slow reads and does not retry timed-out requests automatically", async () => {
  vi.useFakeTimers();
  const cache = client(), load = vi.fn(() => new Promise(() => {}));
  const entry = cache.entry(["slow"], load);
  cache.subscribe(entry, vi.fn());
  await vi.advanceTimersByTimeAsync(15_001);
  expect(entry.snapshot).toMatchObject({ loading: false, refreshing: false, error: "The request timed out. Retry this section." });
  await vi.advanceTimersByTimeAsync(60_000);
  expect(load).toHaveBeenCalledTimes(1);
});

it("invalidates hidden resources without fetching and catches up once on resume", async () => {
  const cache = client(), load = vi.fn().mockResolvedValue("result");
  const detach = cache.attach(), entry = cache.entry(["card"], load);
  cache.subscribe(entry, vi.fn()); await cache.read(entry);
  const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  await cache.invalidate([["card"]]); expect(load).toHaveBeenCalledTimes(1);
  visibility.mockReturnValue("visible"); document.dispatchEvent(new Event("visibilitychange"));
  await cache.read(entry); expect(load).toHaveBeenCalledTimes(2);
  detach();
});

it("evicts unused resources instead of keeping every visited page in memory", async () => {
  const cache = client(), load = async () => "value";
  for (let index = 0; index < 110; index++) {
    const entry = cache.entry(["page", index], load); cache.set(entry, "old");
  }
  expect(cache.entry(["page", 0], load).snapshot.data).toBeUndefined();
});

it("revalidates visible resources when the browser restores a cached page", async () => {
  const cache = client(), load = vi.fn().mockResolvedValue("current state");
  const detach = cache.attach();
  const entry = cache.entry(["memberships"], load);
  cache.subscribe(entry, vi.fn());
  await cache.read(entry);
  window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: false }));
  expect(load).toHaveBeenCalledTimes(1);
  window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
  await cache.read(entry);
  expect(load).toHaveBeenCalledTimes(2);
  detach();
});

it("labels offline data and catches up once on reconnect without replaying work", async () => {
  const cache = client(), load = vi.fn().mockResolvedValue("last saved state");
  const detach = cache.attach(), entry = cache.entry(["card"], load);
  cache.subscribe(entry, vi.fn()); await cache.read(entry);
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  window.dispatchEvent(new Event("offline"));
  await cache.invalidate([["card"]]);
  expect(entry.snapshot).toMatchObject({ data: "last saved state", error: expect.stringContaining("offline") });
  expect(load).toHaveBeenCalledTimes(1);
  online.mockReturnValue(true);
  window.dispatchEvent(new Event("online")); window.dispatchEvent(new Event("focus"));
  await cache.read(entry);
  expect(load).toHaveBeenCalledTimes(2); expect(entry.snapshot.error).toBeUndefined();
  detach();
});

it("routes late response updates to a revisited resource after inactive eviction", async () => {
  const cache = client(), load = async () => ["saved"];
  const evicted = cache.entry(["large"], load);
  cache.set(evicted, Array.from({ length: 1001 }, () => "old"));
  const revisited = cache.entry(["large"], load);
  expect(revisited).not.toBe(evicted);
  cache.subscribe(revisited, vi.fn()); await cache.read(revisited);
  cache.update<string[]>(evicted, (current) => [...current, "new item"]);
  expect(revisited.snapshot.data).toEqual(["saved", "new item"]);
});

it("shares invalidations, not entity data, with same-origin tabs and never echoes them", async () => {
  const sent: unknown[] = [];
  const channels: FakeChannel[] = [];
  class FakeChannel {
    onmessage?: (event: MessageEvent<unknown>) => void;
    constructor(readonly name: string) { channels.push(this); }
    postMessage(data: unknown) {
      sent.push(data);
      for (const other of channels) if (other !== this && other.name === this.name) queueMicrotask(() => other.onmessage?.({ data } as MessageEvent));
    }
    close() { channels.splice(channels.indexOf(this), 1); }
  }
  vi.stubGlobal("BroadcastChannel", FakeChannel);
  const first = client(), second = client();
  const detachA = first.attach("provider"), detachB = second.attach("provider");
  const load = vi.fn().mockResolvedValue("authoritative");
  const entry = second.entry(["tools", "provider-one"], load);
  second.subscribe(entry, vi.fn()); await second.read(entry);
  await first.invalidate([["tools", "provider-one"]]);
  await vi.waitFor(() => expect(load).toHaveBeenCalledTimes(2));
  expect(sent).toEqual([[["tools", "provider-one"]]]);
  detachA(); detachB();
});
