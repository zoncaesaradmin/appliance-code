import { useEffect, useRef, useState } from "react";
import { client } from "../../../lib/api";
import { pollVisible } from "../../../platform/visiblePolling";
import type {
  InferenceCatalogEntry,
  InferenceImportProgress,
  InferenceLoadProgress
} from "../../../types";

import { importInFlight, loadInFlight } from "./modelPresentation";

import type { Dispatch, SetStateAction } from "react";

const IMPORT_POLL_MS = 2000;

export function useInferenceOperations(selectedNodeRef: string, setSelectedId: Dispatch<SetStateAction<string>>, refresh: (background?: boolean) => Promise<void>) {
  const [busy, setBusy] = useState("");
  const [importProgress, setImportProgress] = useState<InferenceImportProgress | null>(null);
  const [loadProgress, setLoadProgress] = useState<InferenceLoadProgress | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const busyRef = useRef("");
  busyRef.current = busy;
  useEffect(() => pollVisible(async () => { if (!busyRef.current) await refresh(true); }, 30000), []);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const [download, load] = await Promise.all([
			client.getInferenceImportProgress(selectedNodeRef || undefined),
			client.getInferenceLoadProgress(selectedNodeRef || undefined)
        ]);
        if (cancelled) {
          return;
        }
        if (importInFlight(download.state)) {
          setImportProgress(download);
          setBusy(`download:${download.modelId || "model"}`);
          setSelectedId((current) => current || download.modelId || "");
          return;
        }
        if (loadInFlight(load.state)) {
          setLoadProgress(load);
          setBusy(`load:${load.modelId || "model"}`);
          setSelectedId((current) => current || load.modelId || "");
        }
      } catch {
        // Ignore resume failures; the operator can start a fresh action.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedNodeRef]);

  useEffect(() => {
    if (!importInFlight(importProgress?.state)) {
      return;
    }
    return pollVisible(async (signal) => {
        try {
				const progress = await client.getInferenceImportProgress(importProgress?.nodeRef || selectedNodeRef || undefined, signal);
          if (signal.aborted) return;
          setImportProgress(progress);
          if (progress.state === "complete") {
            setBusy("");
            setMessage(`${progress.modelId || "Model"} downloaded. Enable it to verify runtime compatibility.`);
            await refresh();
            return;
          }
          if (progress.state === "failed") {
            setBusy("");
            setError(progress.error || "Model download failed.");
            return;
          }
          if (progress.state === "idle") {
            setBusy("");
            setImportProgress(null);
          }
        } catch (err) {
          if (signal.aborted) return;
          setBusy("");
          setError(err instanceof Error ? err.message : "Could not read download progress.");
        }
    }, IMPORT_POLL_MS);
	}, [importProgress?.nodeRef, importProgress?.state, selectedNodeRef]);

  useEffect(() => {
    if (!loadInFlight(loadProgress?.state)) {
      return;
    }
    return pollVisible(async (signal) => {
        try {
				const progress = await client.getInferenceLoadProgress(loadProgress?.nodeRef || selectedNodeRef || undefined, signal);
          if (signal.aborted) return;
          setLoadProgress(progress);
          if (progress.state === "ready") {
            setBusy("");
            setMessage(`${progress.modelId || "Model"} is ready for use.`);
            await refresh();
            return;
          }
          if (progress.state === "failed") {
            setBusy("");
            setError(progress.error || "Model load failed.");
            await refresh();
            return;
          }
          if (progress.state === "idle") {
            setBusy("");
            setLoadProgress(null);
          }
        } catch (err) {
          if (signal.aborted) return;
          setBusy("");
          setError(err instanceof Error ? err.message : "Could not read load progress.");
        }
    }, IMPORT_POLL_MS);
  }, [loadProgress?.nodeRef, loadProgress?.state, selectedNodeRef]);

  async function run(label: string, operation: () => Promise<void>, success: string) {
    setBusy(label);
    setError("");
    setMessage("");
    try {
      await operation();
      setMessage(success);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "The inference operation failed.");
    } finally {
      setBusy("");
    }
  }

  async function startDownload(entry: InferenceCatalogEntry) {
    setBusy(`download:${entry.id}`);
    setError("");
    setMessage("");
    try {
      const accepted = await client.importInferenceModel({
        catalogId: entry.id,
        modelId: entry.id,
		source: entry.source,
		...(selectedNodeRef ? { nodeRef: selectedNodeRef } : {})
      });
      setImportProgress(accepted);
      if (accepted.state === "complete") {
        setBusy("");
        setMessage(`${entry.id} downloaded. Enable it to verify runtime compatibility.`);
        await refresh();
      } else if (accepted.state === "failed") {
        setBusy("");
        setError(accepted.error || "Model download failed.");
      }
    } catch (err) {
      setBusy("");
      setImportProgress(null);
      setError(err instanceof Error ? err.message : "The inference operation failed.");
    }
  }

  async function startLoad(modelId: string) {
    setBusy(`load:${modelId}`);
    setError("");
    setMessage("");
    try {
		const accepted = await client.loadInferenceModel(modelId, selectedNodeRef || undefined);
      setLoadProgress(accepted);
      if (accepted.state === "ready") {
        setBusy("");
        setMessage(`${modelId} is ready for use.`);
        await refresh();
      } else if (accepted.state === "failed") {
        setBusy("");
        setError(accepted.error || "Model load failed.");
        await refresh();
      }
    } catch (err) {
      setBusy("");
      setLoadProgress(null);
      setError(err instanceof Error ? err.message : "The inference operation failed.");
    }
  }

  function removeModel(modelId: string) {
    return run(`remove:${modelId}`, () => client.deleteInferenceModel(modelId, selectedNodeRef || undefined), `${modelId} was removed.`);
  }

  return { busy, importProgress, loadProgress, message, error, setError, startDownload, startLoad, removeModel };
}
