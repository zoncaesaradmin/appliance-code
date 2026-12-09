import { Card, EmptyState } from "../../components";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { ResourceLink } from "../../platform/ResourceLink";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderTools } from "./useTools";

export function ProviderToolsPage(props: { catalog: boolean }) {
  const { provider, canManage, tools, action, toggle } = useProviderTools(props.catalog);
  const visible = props.catalog ? tools.data : tools.data?.filter((tool) => tool.enabled);
  return <Card title={props.catalog ? "Platform business tools" : "Business tools"} subtitle={props.catalog ? "Browse supported business tools and choose which this provider uses." : "Tools enabled for this provider, independent of operator offerings."}>
    {provider ? <ReadOnlyNotice canManage={canManage} subject="business tools" /> : <p>Complete your provider profile to enable business tools.</p>}
    <ResourceState {...tools} label="business tools" />
    {visible && (visible.length ? <ul className="workspace-list">{visible.map((tool) => <li className="workspace-resource" key={tool.tool_id}><h2>{tool.name}</h2><p>{tool.description}</p><p className="workspace-resource__meta">{tool.category} · <StatusBadge status={tool.enabled ? "enabled" : "disabled"} label={tool.enabled ? "enabled for this provider" : "available to enable"} /></p>{canManage && <ToggleSwitch name={tool.name} enabled={tool.enabled} disabled={action.workingFor(tool.tool_id) || !!tools.error} onChange={() => toggle(tool)} />}</li>)}</ul> : <EmptyState message={props.catalog ? "No platform business tools are available." : "No business tools are enabled for this provider yet."} />)}
    <ResourceLink className="button button--secondary" href={props.catalog ? "/provider/tools" : "/provider/tools/catalog"}>{props.catalog ? "Back to enabled tools" : "View all platform tools"}</ResourceLink><ActionFeedback {...action} />
  </Card>;
}
