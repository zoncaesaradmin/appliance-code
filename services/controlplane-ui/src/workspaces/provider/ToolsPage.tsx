import { StatusBadge } from "../../platform/components/StatusBadge";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { ActionFeedback, ResourceState } from "./components";
import { useProviderTools } from "./useTools";

export function ProviderToolsPage() {
  const { provider, canManage, tools, action, toggle } = useProviderTools();
  return <section className="workspace-page">
    <h1 className="sr-only">Tools</h1>
    <ResourceState {...tools} label="business tools" empty={tools.data?.length === 0 ? "No business tools are available." : undefined} />
    {!!tools.data?.length && <ul className="provider-resource-list" aria-label="Business tools">
      {tools.data.map(tool => {
        const status = provider ? tool.enabled ? "Enabled" : "Disabled" : "Available";
        return <li className="workspace-resource workspace-row provider-resource-row" key={tool.tool_id}>
          <h2 className="workspace-row__title">{tool.name}</h2>
          <div className="provider-resource-row__controls" role="group" aria-label="Status">
            <StatusBadge status={status.toLowerCase()} label={status} />
            {canManage && <ToggleSwitch name={tool.name} enabled={tool.enabled} showState={false}
              disabled={action.workingFor(tool.tool_id) || !!tools.error} onChange={() => toggle(tool)} />}
          </div>
          <ActionFeedback {...action.feedbackFor(tool.tool_id)} working={action.workingFor(tool.tool_id)}
            workingLabel="Saving tool status…" announceSuccessOnly />
        </li>;
      })}
    </ul>}
  </section>;
}
