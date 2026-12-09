import { useCallback } from "react";
import { useAction, useResource } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import type { ProviderTool } from "./api/types";
import { useProviderContext } from "./ProviderContext";
import { providerResources } from "./resources";

export function useProviderTools(catalog: boolean) {
  const { provider, canManage } = useProviderContext();
  const id = provider?.id;
  const tools = useResource(useCallback(async (signal: AbortSignal): Promise<ProviderTool[]> => {
    if (id) return providerClient.listProviderTools(id, signal);
    if (!catalog) return [];
    return (await providerClient.listBusinessTools(signal)).map((tool) => ({ ...tool, provider_id: "", enabled: false, configuration: {} }));
  }, [id, catalog]), { key: providerResources.tools(id || (catalog ? "public" : "unavailable")) });
  const action = useAction();
  function toggle(tool: ProviderTool) {
    if (!id || !canManage) return;
    void action.run(() => providerClient.setProviderTool(id, tool.tool_id, { enabled: !tool.enabled, configuration: tool.configuration }), (saved) => tools.update((current) => current.map((entry) => entry.tool_id === saved.tool_id ? saved : entry)), (saved) => `${tool.name} ${saved.enabled ? "enabled" : "disabled"}.`, tools.retry, tool.tool_id);
  }
  return { provider, canManage, tools, action, toggle };
}
