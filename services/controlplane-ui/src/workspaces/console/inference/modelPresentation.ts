import type {
  InferenceCatalogEntry,
  InferenceImportProgress,
  InferenceLoadProgress,
  InferenceModel,
  InferenceModelCapabilities,
  InferenceRuntimeStatus
} from "../../../types";

const PARAM_HINT = /(\d+(?:\.\d+)?)\s*([MmBb])(?:[-_]|\b)/;

const CHAT_ONLY_CAPABILITIES: InferenceModelCapabilities = {
  experiences: ["chat"],
  toolCalling: false,
  responsesCompatible: false,
  codexCompatible: false,
  verification: "chat-only"
};

export function capabilitiesFor(model?: InferenceModel, entry?: InferenceCatalogEntry): InferenceModelCapabilities {
  return model?.capabilities ?? entry?.capabilities ?? CHAT_ONLY_CAPABILITIES;
}

export function experienceLabel(capabilities: InferenceModelCapabilities): string {
  if (capabilities.verification === "unverified") return "Capability unverified";
  return capabilities.codexCompatible ? "Tool capable" : "Chat capable";
}

/** Soften catalog LastError for expected partial/upstream refresh noise. */
export function catalogStatusPresentation(raw: string): { text: string; tone: "error" | "info" } {
  const text = raw.trim();
  if (!text) {
    return { text: "", tone: "info" };
  }
  if (text.startsWith("Catalog partially refreshed")) {
    return {
      text: "Model catalog partially refreshed from upstream; retry scheduled. Downloaded models and prior candidates remain available.",
      tone: "info"
    };
  }
  if (text.startsWith("Catalog refresh failed; retaining the previous catalog")) {
    return {
      text: "Model catalog refresh failed; retaining the previous catalog. Downloaded models remain available.",
      tone: "info"
    };
  }
  return { text, tone: "error" };
}

export function formatGiB(bytes: number): string {
  if (bytes <= 0) {
    return "unknown";
  }
  const value = bytes / 1024 ** 3;
  return `${value >= 10 ? value.toFixed(0) : value.toFixed(1)} GiB`;
}

export function formatParamCount(params: number): string {
  if (params >= 1e9) {
    const billions = params / 1e9;
    return `${billions >= 10 ? billions.toFixed(0) : billions.toFixed(1)}B`;
  }
  if (params >= 1e6) {
    const millions = params / 1e6;
    return `${millions >= 10 ? millions.toFixed(0) : millions.toFixed(1)}M`;
  }
  return `${Math.max(1, Math.round(params))}`;
}

/** Estimated parameter/scale rank used for catalog sorting (matches manager). */
export function catalogEntrySizeRank(entry: InferenceCatalogEntry): number {
  const named = entry.id.match(PARAM_HINT);
  if (named) {
    const amount = Number(named[1]);
    const unit = named[2].toUpperCase();
    if (Number.isFinite(amount) && amount > 0) {
      return amount * (unit === "B" ? 1e9 : 1e6);
    }
  }
  if (entry.downloadBytes > 0) {
    return entry.downloadBytes / 2;
  }
  return entry.memoryBytes;
}

export function sortCatalogEntries(
  entries: InferenceCatalogEntry[],
  sort: "parameters" | "memory" | "name" = "parameters",
  order: "asc" | "desc" = "desc"
): InferenceCatalogEntry[] {
  const descending = order === "desc";
  return [...entries].sort((left, right) => {
    let cmp = 0;
    if (sort === "memory") {
      cmp = left.memoryBytes - right.memoryBytes;
    } else if (sort === "name") {
      cmp = left.id.localeCompare(right.id);
    } else {
      cmp = catalogEntrySizeRank(left) - catalogEntrySizeRank(right);
    }
    if (cmp !== 0) {
      return descending ? -cmp : cmp;
    }
    return left.id.localeCompare(right.id);
  });
}

export function importInFlight(state: InferenceImportProgress["state"] | undefined): boolean {
  return state === "downloading" || state === "verifying" || state === "installing";
}

export function loadInFlight(state: InferenceLoadProgress["state"] | undefined): boolean {
  return state === "loading";
}

export function progressLabel(progress: InferenceImportProgress): string {
  if (progress.message) {
    return progress.message;
  }
  switch (progress.state) {
    case "downloading":
      return "Downloading model files";
    case "verifying":
      return "Verifying downloaded model";
    case "installing":
      return "Installing model";
    case "complete":
      return "Model downloaded";
    case "failed":
      return progress.error || "Download failed";
    default:
      return "Preparing download";
  }
}

export function servingStatusLabel(status: InferenceRuntimeStatus): string {
  switch (status.servingState) {
    case "loading":
      return status.loadedModelId ? `Loading… (${status.loadedModelId})` : "Loading…";
    case "ready":
      return status.loadedModelId ? `Ready for use (${status.loadedModelId})` : "Ready for use";
    case "failed":
      return status.loadedModelId ? `Load failed (${status.loadedModelId})` : "Load failed";
    default:
      return "Inactive";
  }
}

/** Best-effort size line for the selected catalog entry. */
export function modelCapacitySummary(entry: InferenceCatalogEntry, limit = 120): string {
  const parts: string[] = [];
  const named = entry.id.match(PARAM_HINT);
  if (named) {
    const amount = Number(named[1]);
    const unit = named[2].toUpperCase();
    if (Number.isFinite(amount) && amount > 0) {
      parts.push(`~${amount % 1 === 0 ? amount.toFixed(0) : amount}${unit} params`);
    }
  } else if (entry.downloadBytes > 0) {
    // FP16 weights are roughly 2 bytes/parameter; download size is a usable stand-in.
    parts.push(`~${formatParamCount(entry.downloadBytes / 2)} params (est.)`);
  }
  if (entry.downloadBytes > 0) {
    parts.push(`download ${formatGiB(entry.downloadBytes)}`);
  }
  if (entry.memoryBytes > 0) {
    parts.push(`est. model ${formatGiB(entry.memoryBytes)}`);
  }
  if (entry.requiredBytes && entry.requiredBytes > 0) {
    parts.push(`load needs ${formatGiB(entry.requiredBytes)}`);
  }
  if (parts.length === 0) {
    return "Capacity details unavailable for this model.";
  }
  const summary = parts.join(" · ");
  return summary.length <= limit ? summary : `${summary.slice(0, Math.max(0, limit - 1)).trimEnd()}…`;
}
