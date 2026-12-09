import { useMemo, useState } from "react";
import type { InferenceCatalog, InferenceModel, InferenceRuntimeStatus } from "../../../types";
import { buildOpenAIClientSettings, contextWindowFromLaunchArguments, inferenceClientOrigin } from "./clientSettings";
import { capabilitiesFor } from "./modelPresentation";

type SettingsInput = {
  readyModelId: string;
  status: InferenceRuntimeStatus | null;
  models: InferenceModel[];
  catalog: InferenceCatalog | null;
  canonicalOrigin?: string;
  onError: (message: string) => void;
};

export function useInferenceClientSettings({ readyModelId, status, models, catalog, canonicalOrigin, onError }: SettingsInput) {
  const clientOrigin = inferenceClientOrigin(canonicalOrigin, window.location.origin);
  const [showClientSettings, setShowClientSettings] = useState(false);
  const [copiedKey, setCopiedKey] = useState("");
  const readyContextWindow = useMemo(() => {
    if (!readyModelId) {
      return undefined;
    }
    // Prefer the live engine window from status. Catalog/inventory launch args
    // can still carry the model-card limit (e.g. 32768) after Load planned 8192.
    const fromStatus =
      status?.servingState === "ready" &&
      status.loadedModelId === readyModelId &&
      typeof status.maxModelLen === "number" &&
      status.maxModelLen > 0
        ? Math.trunc(status.maxModelLen)
        : undefined;
    if (fromStatus) {
      return fromStatus;
    }
    const installed = models.find((model) => model.id === readyModelId);
    const fromInstalled = contextWindowFromLaunchArguments(installed?.launchArguments);
    if (fromInstalled) {
      return fromInstalled;
    }
    const fromCatalog = catalog?.items?.find((entry) => entry.id === readyModelId);
    return contextWindowFromLaunchArguments(fromCatalog?.launchArguments);
  }, [catalog?.items, models, readyModelId, status?.loadedModelId, status?.maxModelLen, status?.servingState]);
  const readyModel = models.find((model) => model.id === readyModelId);
  const readyCapabilities = capabilitiesFor(readyModel);
  const clientSettings =
    readyModelId && clientOrigin && readyCapabilities.codexCompatible
      ? buildOpenAIClientSettings({
          origin: clientOrigin,
          modelId: readyModelId,
          contextWindow: readyContextWindow
        })
      : null;

  async function copyText(key: string, value: string) {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey((current) => (current === key ? "" : current)), 2000);
    } catch {
      onError("Could not copy to the clipboard. Select the text and copy it manually.");
    }
  }

  return { readyCapabilities, clientSettings, showClientSettings, setShowClientSettings, copiedKey, copyText };
}
