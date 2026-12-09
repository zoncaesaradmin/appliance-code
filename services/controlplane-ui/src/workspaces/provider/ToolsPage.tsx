import React, { useCallback } from "react";
import { Card, EmptyState } from "../../components";
import { providerClient } from "./api/provider";
import type { ProviderTool } from "./api/types";
import { useProviderContext } from "./ProviderContext";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useAction, useResource } from "../../platform/useResource";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { providerResources } from "./resources";
import { ResourceLink } from "../../platform/ResourceLink";

export function ProviderToolsPage(props: { catalog: boolean }) {
  const { provider, canManage } = useProviderContext();
  const id = provider?.id;
  const tools = useResource(useCallback(async (signal: AbortSignal): Promise<ProviderTool[]> => {
    if (id) return providerClient.listProviderTools(id, signal);
    if (!props.catalog) return [];
    return (await providerClient.listBusinessTools(signal)).map((tool) => ({ ...tool, provider_id: "", enabled: false, configuration: {} }));
  }, [id, props.catalog]), { key: providerResources.tools(id || (props.catalog ? "public" : "unavailable")) });
  const action = useAction();
  const visible = props.catalog ? tools.data : tools.data?.filter((tool) => tool.enabled);
  function toggle(tool: ProviderTool) {
    if (!id || !canManage) return;
    void action.run(() => providerClient.setProviderTool(id, tool.tool_id, { enabled: !tool.enabled, configuration: tool.configuration }), (saved) => tools.update((current) => current.map((entry) => entry.tool_id === saved.tool_id ? saved : entry)), (saved) => `${tool.name} ${saved.enabled ? "enabled" : "disabled"}.`, tools.retry, tool.tool_id);
  }
  return <Card title={props.catalog ? "Platform business tools" : "Business tools"} subtitle={props.catalog ? "Browse supported business tools and choose which this provider uses." : "Tools enabled for this provider, independent of operator offerings."}>
    {provider ? <ReadOnlyNotice canManage={canManage} subject="business tools" /> : <p>Complete your provider profile to enable business tools.</p>}
    <ResourceState {...tools} label="business tools" />
    {visible && (visible.length ? <ul className="workspace-list">{visible.map((tool) => <li className="workspace-resource" key={tool.tool_id}><h2>{tool.name}</h2><p>{tool.description}</p><p className="workspace-resource__meta">{tool.category} · <StatusBadge status={tool.enabled ? "enabled" : "disabled"} label={tool.enabled ? "enabled for this provider" : "available to enable"} /></p>{canManage && <ToggleSwitch name={tool.name} enabled={tool.enabled} disabled={action.workingFor(tool.tool_id) || !!tools.error} onChange={() => toggle(tool)} />}</li>)}</ul> : <EmptyState message={props.catalog ? "No platform business tools are available." : "No business tools are enabled for this provider yet."} />)}
    <ResourceLink className="button button--secondary" href={props.catalog ? "/provider/tools" : "/provider/tools/catalog"}>{props.catalog ? "Back to enabled tools" : "View all platform tools"}</ResourceLink><ActionFeedback {...action} />
  </Card>;
}
