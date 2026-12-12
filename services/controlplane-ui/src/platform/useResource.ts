import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useResourceClient } from "./ResourceBoundary";
import { ResourceClient, type ResourceKey, type ResourceSnapshot } from "./resources";
import { reconcileMutationFailure } from "./mutationFailure";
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

type ActionOutcome = { error?: string; message?: string };
type ActionFeedbackState = {
  byKey: Map<string, ActionOutcome>;
  errorKey?: string;
  messageKey?: string;
};

export function useAction() {
  const scope = useResourceClient();
  const active = useRef(false);
  const busy = useRef(new Set<string>());
  const [workingKeys, setWorkingKeys] = useState<Set<string>>(new Set());
  const working = workingKeys.size > 0;
  const [feedback, setFeedback] = useState<ActionFeedbackState>(() => ({ byKey: new Map() }));
  useEffect(() => { active.current = true; return () => { active.current = false; }; }, []);

  function record(key: string, kind: keyof ActionOutcome, value: string) {
    setFeedback(current => {
      const byKey = new Map(current.byKey);
      byKey.set(key, { ...byKey.get(key), [kind]: value });
      return { ...current, byKey, [kind === "error" ? "errorKey" : "messageKey"]: key };
    });
  }

  function clearFeedback(key?: string) {
    setFeedback(current => {
      const byKey = key === undefined ? new Map<string, ActionOutcome>() : new Map(current.byKey);
      if (key !== undefined) byKey.delete(key);
      return { byKey };
    });
  }

  async function run<T>(action: () => Promise<T>, onSuccess: (result: T) => unknown, success: string | ((result: T) => string), reconcileOnError?: () => unknown, key = "form") {
    if (busy.current.has(key)) return;
    busy.current.add(key);
    setWorkingKeys(new Set(busy.current)); clearFeedback(key);
    try {
      const result = await action();
      if (scope && !scope.current()) return;
      if (scope || active.current) {
        if (active.current) record(key, "message", typeof success === "function" ? success(result) : success);
        const refreshError = "Saved, but the latest view could not be loaded. Refresh the affected section.";
        try {
          const refreshed = await onSuccess(result);
          if (active.current && reconciliationFailed(refreshed)) record(key, "error", refreshError);
        } catch {
          if (active.current) record(key, "error", refreshError);
        }
      }
    } catch (reason) {
      if (scope && !scope.current()) return;
      if (active.current) record(key, "error", reason instanceof Error ? reason.message : "Request failed.");
      await reconcileMutationFailure(reason, scope, reconcileOnError);
    } finally {
      busy.current.delete(key);
      if (active.current) setWorkingKeys(new Set(busy.current));
    }
  }
  const { byKey, errorKey, messageKey } = feedback;
  return {
    working, workingFor: (key: string) => workingKeys.has(key),
    feedbackFor: (key: string) => ({ error: byKey.get(key)?.error ?? "", message: byKey.get(key)?.message ?? "" }),
    error: (errorKey === undefined ? "" : byKey.get(errorKey)?.error) ?? "", errorKey,
    message: (messageKey === undefined ? "" : byKey.get(messageKey)?.message) ?? "", messageKey,
    run, clearFeedback
  };
}
