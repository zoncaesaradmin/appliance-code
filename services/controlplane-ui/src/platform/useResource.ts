import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useResourceClient } from "./ResourceBoundary";
import { ResourceClient, type ResourceKey, type ResourceSnapshot } from "./resources";
import { ApiError } from "./api/transport";
const reconciliationFailed = (value: unknown): boolean => Array.isArray(value) ? value.some(reconciliationFailed) : !!value && typeof value === "object" && "error" in value && !!value.error;

export function useResource<T>(load: (signal: AbortSignal) => Promise<T>, options: { key: ResourceKey; staleTime?: number; timeoutMs?: number }) {
  const shared = useResourceClient();
  const [local] = useState(() => new ResourceClient());
  const client = shared || local;
  const key = options.key;
  const id = JSON.stringify(key);
  const entry = useMemo(() => client.entry(key, load, options.staleTime, options.timeoutMs), [client, id]);
  entry.load = load;
  entry.staleTime = options.staleTime ?? 30_000;
  entry.timeoutMs = options.timeoutMs ?? 15_000;
  const subscribe = useCallback((listener: () => void) => client.subscribe(entry, listener), [client, entry]);
  const getSnapshot = useCallback(() => entry.snapshot as ResourceSnapshot<T>, [entry]);
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  useEffect(() => client === local ? local.attach() : undefined, [client, local]);
  const retry = useCallback(async () => {
    const snapshots = await client.invalidate([entry.key], true, false);
    return snapshots[0] || entry.snapshot;
  }, [client, entry]);
  const reconcile = useCallback(async () => {
    const snapshots = await client.invalidate([entry.key]);
    return snapshots[0] || entry.snapshot;
  }, [client, entry]);
  const update = useCallback((change: (current: T) => T) => client.update(entry, change), [client, entry]);
  const setData = useCallback((data: T) => client.set(entry, data), [client, entry]);
  const revalidate = useCallback(async () => { await client.read(entry); return entry.snapshot; }, [client, entry]);
  return { ...state, retry, reconcile, revalidate, update, setData, invalidate: client.invalidate.bind(client) };
}

export function useAction() {
  const scope = useResourceClient();
  const active = useRef(false);
  const busy = useRef(new Set<string>());
  const [workingKeys, setWorkingKeys] = useState<Set<string>>(new Set());
  const working = workingKeys.size > 0;
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => { active.current = true; return () => { active.current = false; }; }, []);
  async function run<T>(action: () => Promise<T>, onSuccess: (result: T) => unknown, success: string | ((result: T) => string), reconcileOnError?: () => unknown, key = "form") {
    if (busy.current.has(key)) return;
    busy.current.add(key);
    setWorkingKeys(new Set(busy.current)); setError(""); setMessage("");
    try {
      const result = await action();
      if (scope && !scope.current()) return;
      if (scope || active.current) {
        if (active.current) setMessage(typeof success === "function" ? success(result) : success);
        try {
          const refreshed = await onSuccess(result);
          if (active.current && reconciliationFailed(refreshed)) setError("Saved, but the latest view could not be loaded. Refresh the affected section.");
        } catch {
          if (active.current) setError("Saved, but the latest view could not be loaded. Refresh the affected section.");
        }
      }
    } catch (reason) {
      if (active.current) setError(reason instanceof Error ? reason.message : "Request failed.");
      if (reason instanceof ApiError && reason.status === 401 && scope?.current()) scope.expire();
      // Validation failures did not write. Conflicts/permission changes and lost
      // write acknowledgements need a fresh baseline, never an automatic replay.
      if ((!scope || scope.current()) && reason instanceof ApiError && [0, 403, 409].includes(reason.status)) {
        try { await reconcileOnError?.(); } catch { /* Original write error remains visible. */ }
      }
    } finally {
      busy.current.delete(key);
      if (active.current) setWorkingKeys(new Set(busy.current));
    }
  }
  return { working, workingFor: (key: string) => workingKeys.has(key), error, message, run };
}
