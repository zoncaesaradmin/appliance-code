import { StatusBadge } from "../../platform/components/StatusBadge";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { ResourceState } from "./components";
import { useProviderTools } from "./useTools";

export function ProviderToolsPage() {
  const { provider, canManage, tools, action, toggle } = useProviderTools();
  return <section className="mobile-workspace__page">
    <h1 className="sr-only">Tools</h1>
    <ResourceState {...tools} label="business tools" />
    {tools.data && (tools.data.length ? <ul className="provider-resource-list" aria-label="Business tools">
      {tools.data.map(tool => {
        const status = provider ? tool.enabled ? "Enabled" : "Disabled" : "Available";
        return <li className="workspace-resource provider-resource-row provider-tool-row" key={tool.tool_id}>
          <h2>{tool.name}</h2>
          <div className="provider-resource-row__controls" role="group" aria-label="Status">
            <StatusBadge status={status.toLowerCase()} label={status} />
            {canManage && <ToggleSwitch name={tool.name} enabled={tool.enabled} showState={false}
              disabled={action.workingFor(tool.tool_id) || !!tools.error} onChange={() => toggle(tool)} />}
          </div>
        </li>;
      })}
    </ul> : !tools.error && <p className="workspace-muted">No business tools are available.</p>)}
    {action.error && <p className="workspace-feedback workspace-feedback--error" role="alert">{action.error}</p>}
    <span className="sr-only" role="status">{action.working ? "Saving tool status…" : action.message}</span>
  </section>;
}
