import { useState } from "react";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { MoreZonities } from "../platform/components/ZonityPicker";
import { useAction, useResource } from "../platform/useResource";
import { operatorClient } from "../workspaces/operator/api";
import { UnitDirectoryEditor } from "../workspaces/units/UnitDirectoryEditor";

export function OperatorUnitsPage() {
  const [selected, setSelected] = useState("");
  const zonities = useResource(signal => operatorClient.listZonityAdministrators("", 0, signal), { key: ["operator", "unit-zonities"] });
  const pageAction = useAction();
  const next = zonities.data?.next_offset;
  return <section className="workspace-page">
    <WorkspacePageHeading title="Units" />
    <ResourceState {...zonities} label="Zonities" empty={zonities.data && !zonities.data.zonities.length ? "No Zonities available." : undefined} />
    {!!zonities.data?.zonities.length && <label className="workspace-field">Zonity
      <select className="workspace-input" value={selected} onChange={event => setSelected(event.target.value)}>
        <option value="">Choose a Zonity</option>
        {zonities.data.zonities.map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
      </select>
    </label>}
    {next !== undefined && <MoreZonities disabled={pageAction.working} onClick={() => void pageAction.run(
      () => operatorClient.listZonityAdministrators("", next),
      page => zonities.update(current => ({ ...page, zonities: [...current.zonities, ...page.zonities] })), ""
    )} />}
    <ActionFeedback {...pageAction} workingLabel="Loading more Zonities…" />
    {selected && <UnitDirectoryEditor key={selected} zonity={selected} audience="operator" />}
  </section>;
}
