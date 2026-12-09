/** Origin used for OpenAI-compatible client config (no trailing slash).
 * Prefer the LAN mDNS name (<appliance-name>.local) over the internal DNS
 * zone (*.appliance.internal) so copied settings work from operator laptops
 * that resolve mDNS but may not use the appliance.internal zone. */
export function inferenceClientOrigin(canonicalOrigin?: string, fallbackOrigin?: string): string {
  const raw = (canonicalOrigin || fallbackOrigin || "").trim().replace(/\/$/, "");
  return rewriteApplianceInternalOriginToLocal(raw);
}

/** Map https://name.appliance.internal[:port] → https://name.local[:port]. */
export function rewriteApplianceInternalOriginToLocal(origin: string): string {
  const raw = origin.trim().replace(/\/$/, "");
  if (!raw) {
    return raw;
  }
  try {
    const parsed = new URL(raw);
    const host = parsed.hostname.toLowerCase();
    const suffix = ".appliance.internal";
    if (host.endsWith(suffix) && host.length > suffix.length) {
      const applianceName = host.slice(0, -suffix.length);
      if (applianceName && !applianceName.includes(".")) {
        parsed.hostname = `${applianceName}.local`;
        // URL#toString keeps a trailing slash for bare origins; strip it.
        return parsed.toString().replace(/\/$/, "");
      }
    }
  } catch {
    // Fall through and return the original string when URL parsing fails.
  }
  return raw;
}

/** OpenAI-compatible base URL published by the appliance Traefik route. */
export function inferenceOpenAIBaseURL(origin: string): string {
  return `${inferenceClientOrigin(origin)}/inference/v1`;
}

export function contextWindowFromLaunchArguments(argumentsList?: string[]): number | undefined {
  if (!argumentsList) {
    return undefined;
  }
  for (let index = 0; index + 1 < argumentsList.length; index++) {
    if (argumentsList[index] !== "--max-model-len") {
      continue;
    }
    const parsed = Number(argumentsList[index + 1]);
    if (Number.isFinite(parsed) && parsed > 0) {
      return Math.trunc(parsed);
    }
  }
  return undefined;
}

export type OpenAIClientSettings = {
  baseURL: string;
  modelId: string;
  contextWindow?: number;
  providerToml: string;
  catalogJson: string;
  instructions: string;
  copyAll: string;
};

/** Build copyable OpenAI / Codex client settings from the currently ready model. */
export function buildOpenAIClientSettings(input: {
  origin: string;
  modelId: string;
  contextWindow?: number;
}): OpenAIClientSettings {
  const baseURL = inferenceOpenAIBaseURL(input.origin);
  const modelId = input.modelId.trim();
  const knownWindow = input.contextWindow && input.contextWindow > 0 ? input.contextWindow : undefined;
  // Prefer the appliance-served window. When unknown, omit a fake default so
  // clients are not told 8192 while vLLM is still running at something else.
  const contextWindow = knownWindow ?? 0;
  const truncationLimit =
    contextWindow > 0 ? Math.max(256, Math.min(10000, Math.floor(contextWindow / 2))) : 4096;
  const contextWindowLine =
    contextWindow > 0
      ? `model_context_window = ${contextWindow}`
      : `# model_context_window = <reload the model, then copy again>`;
  const providerToml = `model = "${modelId}"
model_provider = "appliance"
${contextWindowLine}
model_catalog_json = "/path/to/zon_model_catalog.json"

[model_providers.appliance]
name = "ZON appliance"
base_url = "${baseURL}"
env_key = "INFERENCE_API_KEY"
wire_api = "responses"`;

  // Codex 0.154+ requires a full catalog entry shape (not a minimal slug map).
  // Keep this aligned with a known-working local vLLM profile catalog.
  const catalogModel: Record<string, unknown> = {
    slug: modelId,
    display_name: modelId,
    description: `Model currently ready on the ZON appliance (${modelId}).`,
    base_instructions: `You are Codex, a coding agent using ${modelId} on the ZON appliance. You and the user share the same workspace. Help the user inspect, modify, test, and understand code. Use the available tools to inspect files, edit code, run commands, and verify changes. Be concise, accurate, and pragmatic.`,
    default_reasoning_level: "medium",
    supported_reasoning_levels: [
      {
        effort: "medium",
        description: "Default reasoning level"
      }
    ],
    shell_type: "shell_command",
    visibility: "list",
    supported_in_api: true,
    priority: 100,
    minimal_client_version: "0.130.0",
    availability_nux: null,
    upgrade: null,
    support_verbosity: false,
    default_verbosity: null,
    apply_patch_tool_type: "freeform",
    web_search_tool_type: "text",
    input_modalities: ["text"],
    supports_image_detail_original: false,
    truncation_policy: {
      mode: "tokens",
      limit: truncationLimit
    },
    supports_parallel_tool_calls: true,
    auto_compact_token_limit: null,
    reasoning_summary_format: "none",
    default_reasoning_summary: "none",
    experimental_supported_tools: [],
    available_in_plans: [],
    supports_search_tool: false,
    supports_reasoning_summaries: false
  };
  if (contextWindow > 0) {
    catalogModel.context_window = contextWindow;
  }
  const catalogJson = JSON.stringify({ models: [catalogModel] }, null, 2);

  const instructions = [
    "Copy this into your OpenAI-compatible client.",
    "",
    "1. Provider / profile config (for example ~/.codex/zon.config.toml):",
    "   - Set base_url to the value below.",
    "   - Set model to the served model id below.",
    "   - Point model_catalog_json at a separate catalog file.",
    "   - Put an appliance API token in the env var named by env_key (needs inference.use).",
    "",
    "2. Model catalog file (for example ~/.codex/zon_model_catalog.json):",
    "   - Paste the JSON catalog below (complete Codex catalog entry).",
    "   - Keep the slug equal to the served model id.",
    "",
    "3. After you enable a different model on the appliance, copy these settings again.",
    "   Context window matches the loaded engine --max-model-len (served window, not the raw model card).",
    "",
    `Base URL: ${baseURL}`,
    `Model: ${modelId}`,
    `Context window: ${
      contextWindow > 0
        ? String(contextWindow)
        : "unknown until Load refreshes launch settings — reload the model, then copy again"
    }`
  ].join("\n");

  const copyAll = [instructions, "", "--- provider config ---", providerToml, "", "--- model catalog ---", catalogJson].join(
    "\n"
  );

  return {
    baseURL,
    modelId,
    contextWindow: contextWindow > 0 ? contextWindow : undefined,
    providerToml,
    catalogJson,
    instructions,
    copyAll
  };
}
