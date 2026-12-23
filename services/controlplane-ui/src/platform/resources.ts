/** Session-owned resource cache. No credentials or private data leave memory. */
export type ResourceKey = readonly (string | number | boolean | null)[];
export type ResourceSnapshot<T> = { data?: T; error?: string; loading: boolean; refreshing: boolean };
type Entry = {
  key: ResourceKey;
  snapshot: ResourceSnapshot<unknown>;
  load: (signal: AbortSignal) => Promise<unknown>;
  staleTime: number;
  updated: number;
  used: number;
  generation: number;
  listeners: Set<() => void>;
  flight?: Promise<void>;
  controller?: AbortController;
  backgroundAt: number;
  timeoutMs: number;
};
const prefixMatches = (key: ResourceKey, prefix: ResourceKey) => prefix.every((part, index) => part === key[index]);
const visible = () => typeof document === "undefined" || document.visibilityState !== "hidden";

export class ResourceClient {
  private entries = new Map<string, Entry>();
  private running = 0;
  private queue: Array<() => void> = [];
  private epoch = 0;
  private attached = false;
  private closed = false;
  private channel?: BroadcastChannel;
  private incoming: ResourceKey[] = [];
  private onUnauthorized?: () => void;
  constructor(private readonly now = () => Date.now(), private readonly scopeCurrent = () => true) {}

  entry(key: ResourceKey, load: Entry["load"], staleTime = 30_000, timeoutMs = 15_000): Entry {
    this.prune();
    const id = JSON.stringify(key);
    let entry = this.entries.get(id);
    if (!entry) {
      entry = { key, load, staleTime, updated: 0, used: this.now(), generation: 0,
        snapshot: { loading: true, refreshing: false }, listeners: new Set(), backgroundAt: -Infinity, timeoutMs };
      this.entries.set(id, entry);
    }
    entry.load = load;
    entry.staleTime = staleTime;
    entry.timeoutMs = timeoutMs;
    entry.used = this.now();
    this.entries.delete(id);
    this.entries.set(id, entry);
    this.prune();
    return entry;
  }
  current() { return !this.closed && this.scopeCurrent(); }
  private publish(entry: Entry, snapshot: ResourceSnapshot<unknown>) {
    if (!this.current()) return;
    entry.snapshot = snapshot;
    entry.listeners.forEach((listener) => listener());
  }
  subscribe(entry: Entry, listener: () => void) {
    entry.listeners.add(listener);
    void this.read(entry);
    return () => {
      entry.listeners.delete(listener);
      entry.used = this.now();
      queueMicrotask(() => { if (!entry.listeners.size) entry.controller?.abort(); });
    };
  }
  private stale(entry: Entry) { return entry.updated === 0 || this.now() - entry.updated >= entry.staleTime; }
  async read(entry: Entry, force = false, { keepError = false } = {}): Promise<void> {
    if (!this.current()) return;
    if (typeof navigator !== "undefined" && navigator.onLine === false) {
      entry.updated = 0;
      this.publish(entry, { ...entry.snapshot, loading: false, refreshing: false, error: "You are offline. Reconnect to load the latest state." });
      return;
    }
    if (force) { entry.generation++; entry.updated = 0; }
    if (entry.flight) {
      const previous = entry.generation;
      await entry.flight;
      if (!entry.listeners.size || !this.current()) return;
      if (!this.closed && previous !== entry.generation && this.stale(entry)) return this.read(entry);
      if (!this.closed && force && this.stale(entry) && !entry.snapshot.error) return this.read(entry);
      return;
    }
    if (!this.stale(entry)) return;
    const epoch = this.epoch, generation = entry.generation;
    const controller = new AbortController();
    let timedOut = false;
    entry.controller = controller;
    this.publish(entry, { ...entry.snapshot, error: keepError ? entry.snapshot.error : undefined, loading: entry.snapshot.data === undefined, refreshing: entry.snapshot.data !== undefined });
    entry.flight = (async () => {
      await this.slot(force);
      const timer = setTimeout(() => { timedOut = true; controller.abort(new Error("The request timed out. Retry this section.")); }, entry.timeoutMs);
      let detach = () => {};
      try {
        controller.signal.throwIfAborted();
        const cancelled = new Promise<never>((_, reject) => {
          const abort = () => reject(controller.signal.reason);
          controller.signal.addEventListener("abort", abort, { once: true });
          detach = () => controller.signal.removeEventListener("abort", abort);
        });
        const result = await Promise.race([entry.load(controller.signal), cancelled]);
        if (!controller.signal.aborted && epoch === this.epoch && generation === entry.generation) {
          entry.updated = this.now();
          this.publish(entry, { data: result, loading: false, refreshing: false });
        }
      } catch (reason) {
        if ((!controller.signal.aborted || timedOut) && epoch === this.epoch && generation === entry.generation) {
          this.publish(entry, { ...entry.snapshot, loading: false, refreshing: false, error: reason instanceof Error ? reason.message : "Request failed." });
          if (entry.listeners.size && this.current() && reason && typeof reason === "object" && "status" in reason && reason.status === 401) this.expire();
        }
      } finally {
        clearTimeout(timer);
        detach();
        this.running--;
        this.queue.shift()?.();
      }
    })().finally(() => {
      entry.flight = undefined;
      entry.controller = undefined;
      if (epoch !== this.epoch) return;
      if (entry.listeners.size && visible() && ((generation !== entry.generation && this.stale(entry)) || (controller.signal.aborted && !timedOut))) void this.read(entry);
    });
    await entry.flight;
  }
  private async slot(priority: boolean) {
    if (this.running >= 4) await new Promise<void>((resolve) => { if (priority) this.queue.unshift(resolve); else this.queue.push(resolve); });
    this.running++;
  }
  update<T>(entry: Entry, change: (current: T) => T) {
    entry = this.entries.get(JSON.stringify(entry.key)) || entry;
    if (!this.current() || entry.snapshot.data === undefined) return;
    this.set(entry, change(entry.snapshot.data as T));
  }
  set<T>(entry: Entry, data: T) {
    entry = this.entries.get(JSON.stringify(entry.key)) || entry;
    if (!this.current()) return;
    entry.generation++;
    entry.updated = this.now();
    this.publish(entry, { data, loading: false, refreshing: false });
    this.channel?.postMessage([entry.key]);
  }
  async invalidate(prefixes: readonly ResourceKey[], refetch = true, broadcast = true) {
    if (!this.current()) return [];
    if (broadcast && prefixes.length) this.channel?.postMessage(prefixes);
    const affected = [...this.entries.values()].filter((entry) => prefixes.some((prefix) => prefixMatches(entry.key, prefix)));
    affected.forEach((entry) => { entry.generation++; entry.updated = 0; });
    const active = affected.filter((entry) => refetch && entry.listeners.size && visible());
    await Promise.all(active.map((entry) => this.read(entry, true)));
    return active.map((entry) => entry.snapshot);
  }
  private resume = () => {
    if (!visible() || this.closed || (typeof navigator !== "undefined" && navigator.onLine === false)) return;
    for (const entry of this.entries.values()) {
      if (entry.listeners.size && this.stale(entry) && this.now() - entry.backgroundAt >= 10_000) {
        entry.backgroundAt = this.now();
        void this.read(entry, false, { keepError: true });
      }
    }
    this.prune();
  };
  private offline = () => {
    for (const entry of this.entries.values()) {
      if (!entry.listeners.size) continue;
      entry.backgroundAt = -Infinity;
      entry.controller?.abort();
      void this.read(entry);
    }
  };
  private restore = (event: PageTransitionEvent) => {
    if (!event.persisted || !visible() || !this.current() || navigator.onLine === false) return;
    for (const entry of this.entries.values()) {
      if (!entry.listeners.size || entry.flight) continue;
      entry.updated = 0;
      entry.backgroundAt = this.now();
      void this.read(entry, false, { keepError: true });
    }
  };
  attach(channelName?: string, onSessionReset?: () => void) {
    this.closed = false;
    this.attached = true;
    this.onUnauthorized = channelName ? () => window.dispatchEvent(new CustomEvent("zon-resource-expired", { detail: channelName.split(":")[0] })) : undefined;
    window.addEventListener("focus", this.resume);
    window.addEventListener("online", this.resume);
    window.addEventListener("offline", this.offline);
    window.addEventListener("pageshow", this.restore);
    document.addEventListener("visibilitychange", this.resume);
    if (channelName && typeof window.BroadcastChannel === "function") {
      this.channel = new window.BroadcastChannel(`zon-resources:${channelName}`);
      this.channel.onmessage = ({ data }: MessageEvent<unknown>) => {
        if (data && typeof data === "object" && "resetSession" in data && data.resetSession === true) { onSessionReset?.(); return; }
        if (!Array.isArray(data) || data.length > 32 || !data.every((key) => Array.isArray(key) && key.length > 0 && key.length <= 12 && key.every((part) => part === null || typeof part === "boolean" || typeof part === "number" || (typeof part === "string" && part.length <= 256)))) return;
        const scheduled = this.incoming.length > 0;
        this.incoming.push(...data);
        if (!scheduled) queueMicrotask(() => { const pending = this.incoming; this.incoming = []; void this.invalidate(pending, true, false); });
      };
    }
    return () => {
      window.removeEventListener("focus", this.resume);
      window.removeEventListener("online", this.resume);
      window.removeEventListener("offline", this.offline);
      window.removeEventListener("pageshow", this.restore);
      document.removeEventListener("visibilitychange", this.resume);
      this.channel?.close();
      this.channel = undefined;
      this.attached = false;
      queueMicrotask(() => { if (!this.attached) this.dispose(); });
    };
  }
  dispose() {
    this.closed = true;
    this.epoch++;
    this.entries.forEach((entry) => entry.controller?.abort());
    this.entries.clear();
    this.channel?.close();
    this.channel = undefined;
  }
  expire() {
    if (!this.current()) return;
    this.entries.forEach((entry) => this.publish(entry, { loading: false, refreshing: false, error: "Sign in again to continue." }));
    this.dispose();
    this.onUnauthorized?.();
  }
  private prune() {
    const inactive = [...this.entries.entries()].filter(([, entry]) => !entry.listeners.size && !entry.flight).sort((a, b) => a[1].used - b[1].used);
    inactive.forEach(([id, entry], index) => {
      const data = entry.snapshot.data;
      const rows = Array.isArray(data) ? data : data && typeof data === "object" && "requests" in data && Array.isArray(data.requests) ? data.requests : [];
      if (rows.length > 1000 || this.now() - entry.used > 300_000 || index < inactive.length - 100) this.entries.delete(id);
    });
  }
}
