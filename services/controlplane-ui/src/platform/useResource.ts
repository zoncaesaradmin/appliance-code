import { useCallback, useEffect, useRef, useState } from "react";

export function useResource<T>(load: (signal: AbortSignal) => Promise<T>) {
  const [revision, setRevision] = useState(0);
  const [state, setState] = useState<{ load: typeof load; revision: number; data?: T; error?: string; loading: boolean }>({ load, revision, loading: true });
  useEffect(() => {
    const controller = new AbortController();
    setState({ load, revision, loading: true });
    void load(controller.signal).then(
      (data) => { if (!controller.signal.aborted) setState({ load, revision, data, loading: false }); },
      (reason) => { if (!controller.signal.aborted) setState({ load, revision, error: reason instanceof Error ? reason.message : "Request failed.", loading: false }); }
    );
    return () => controller.abort();
  }, [load, revision]);
  const retry = useCallback(() => setRevision((value) => value + 1), []);
  const update = useCallback((change: (current: T) => T) => setState((current) => current.data === undefined ? current : { ...current, data: change(current.data) }), []);
  return { ...(state.load === load && state.revision === revision ? state : { loading: true, data: undefined, error: undefined }), retry, update };
}

export function useAction() {
  const active = useRef(false);
  const busy = useRef(false);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => { active.current = true; return () => { active.current = false; }; }, []);
  async function run<T>(action: () => Promise<T>, onSuccess: (result: T) => void, success: string | ((result: T) => string)) {
    if (busy.current) return;
    busy.current = true;
    setWorking(true); setError(""); setMessage("");
    try {
      const result = await action();
      if (active.current) { onSuccess(result); setMessage(typeof success === "function" ? success(result) : success); }
    } catch (reason) {
      if (active.current) setError(reason instanceof Error ? reason.message : "Request failed.");
    } finally {
      busy.current = false;
      if (active.current) setWorking(false);
    }
  }
  return { working, error, message, run };
}
