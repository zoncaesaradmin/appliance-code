import { useEffect, useMemo, useRef, useState } from "react";
import { client } from "../../../lib/api";
import { useResource } from "../../../platform/useResource";
import { pollVisible } from "../../../platform/visiblePolling";
import type {
  InferenceCatalogEntry
} from "../../../types";
import { consoleResources } from "../resources";
import { useInferenceClientSettings } from "./useInferenceClientSettings";
import { useInferenceOperations } from "./useInferenceOperations";

import { capabilitiesFor, catalogStatusPresentation, importInFlight, modelCapacitySummary, sortCatalogEntries } from "./modelPresentation";

export function useInferenceController() {
  const runtime = useResource((signal) => client.getInferenceStatus(signal), { key: consoleResources.inference.runtime, staleTime: 15_000 });
  const inventory = useResource((signal) => client.listInferenceModels(signal), { key: consoleResources.inference.models });
  const discovery = useResource((signal) => client.getInferenceCatalog({ sort: "parameters", order: "desc" }, signal), { key: consoleResources.inference.catalog, staleTime: 3000 });
  const nodeRead = useResource((signal) => client.listInferenceNodes(signal), { key: consoleResources.inference.nodes });
  const identity = useResource((signal) => client.getIdentity(signal), { key: consoleResources.identity });
  const status = runtime.data || null, models = inventory.data || [], catalog = discovery.data || null, nodes = nodeRead.data || [];
	const [selectedNodeRef, setSelectedNodeRef] = useState("");
  const catalogError = discovery.error ? "Model discovery is unavailable. Downloaded models remain accessible." : "";
  const [selectedId, setSelectedId] = useState("");
  const catalogPending = !!catalog && (catalog.refreshing || (!catalog.lastSuccess && !catalog.lastError));
  const discovering = useRef(catalogPending);
  discovering.current = catalogPending;
  const bootstrapAttempts = useRef(0);

  async function refresh(background = false) {
    // Each card publishes independently; the scheduler awaits the complete read set.
    await Promise.all([runtime, inventory, nodeRead, ...(discovering.current ? [] : [discovery])].map((resource) => background ? resource.revalidate() : resource.reconcile()));
  }

  useEffect(() => {
    setSelectedNodeRef((current) => current || nodes.find((node) => node.ready)?.ref || nodes[0]?.ref || "");
  }, [nodeRead.data]);

  useEffect(() => {
    if (!inventory.data || inventory.data.length || bootstrapAttempts.current >= 5) return;
    const timer = window.setTimeout(() => {
      if (document.visibilityState === "hidden") return;
      bootstrapAttempts.current++;
      void inventory.retry();
    }, 2000);
    return () => window.clearTimeout(timer);
  }, [inventory.data]);

  const catalogStatus = catalogStatusPresentation(catalogError || catalog?.lastError || "");
  useEffect(() => {
    if (!catalogPending) {
      return;
    }
    return pollVisible(() => discovery.revalidate(), 3000);
  }, [catalogPending]);

  const operations = useInferenceOperations(selectedNodeRef, setSelectedId, refresh);
  const { busy, importProgress, loadProgress, message, error } = operations;

  const downloaded = useMemo(() => new Set(models.map((model) => model.id)), [models]);
  const options = useMemo(() => {
    const entries = new Map<string, InferenceCatalogEntry>();
    for (const entry of catalog?.items ?? []) {
      if (entry.eligible || downloaded.has(entry.id)) {
        entries.set(entry.id, entry);
      }
    }
    for (const model of models) {
      if (!entries.has(model.id)) {
        entries.set(model.id, {
          id: model.id,
          source: model.id,
          downloadBytes: 0,
          memoryBytes: 0,
          eligible: false,
          reason: "Not in the current eligible catalog"
        });
      }
    }
    return sortCatalogEntries(
      [...entries.values()],
      catalog?.sort ?? "parameters",
      catalog?.order ?? "desc"
    );
  }, [catalog?.items, catalog?.order, catalog?.sort, downloaded, models]);
  const selectableOptions = useMemo(() => options.filter((entry) => entry.eligible), [options]);

  useEffect(() => {
    if (!selectedId && options.length > 0) {
      setSelectedId((options.find((entry) => entry.eligible) ?? options[0]).id);
      return;
    }
    if (selectedId && !options.some((entry) => entry.id === selectedId)) {
      setSelectedId(options[0]?.id ?? "");
    }
  }, [options, selectedId]);

  const selected = options.find((entry) => entry.id === selectedId) ?? null;
	const selectedModel = selected ? models.find((model) => model.id === selected.id) : undefined;
	const selectedCapabilities = capabilitiesFor(selectedModel, selected ?? undefined);
  const selectedDownloaded = selected ? downloaded.has(selected.id) : false;
  const selectedSummary = selected ? modelCapacitySummary(selected) : "";
  const showProgress = importInFlight(importProgress?.state);
  const readyModelId = status?.servingState === "ready" ? status.loadedModelId?.trim() || "" : "";
  // Status instances are the source of truth. The fallback preserves a clear
  // display while talking to an older manager that only reports loadedModelId.
  const enabledInstances = useMemo(() => {
    const instances = (status?.instances ?? []).filter((instance) => instance.models.length > 0);
    if (instances.length > 0) {
      return instances;
    }
    return readyModelId ? [{ id: "default", models: [readyModelId], replicas: 1 }] : [];
  }, [readyModelId, status?.instances]);
  const enabledModelIDs = useMemo(
    () => new Set(enabledInstances.flatMap((instance) => instance.models)),
    [enabledInstances]
  );
  const selectedEnabled = !!selected && enabledModelIDs.has(selected.id);
  const loadBusy = busy.startsWith("load:");
  const loadButtonLabel = selectedEnabled
    ? "Enabled"
    : loadBusy
      ? "Enabling…"
      : enabledModelIDs.size > 0
        ? "Enable on this node"
        : "Enable";
  const settings = useInferenceClientSettings({ readyModelId, status, models, catalog, canonicalOrigin: identity.data?.canonicalOrigin, onError: operations.setError });

  return { status, models, catalog, nodes, inventory, selectedNodeRef, setSelectedNodeRef, selectedId, setSelectedId, busy, importProgress, loadProgress, message, error, catalogStatus, downloaded, options, selectableOptions, selected, selectedCapabilities, selectedDownloaded, selectedSummary, showProgress, readyModelId, enabledInstances, enabledModelIDs, selectedEnabled, loadButtonLabel, ...settings, startDownload: operations.startDownload, startLoad: operations.startLoad, removeModel: operations.removeModel };
}

export type InferenceController = ReturnType<typeof useInferenceController>;
