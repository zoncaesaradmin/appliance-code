import { useState } from "react";
import { Card } from "../../components";
import { useAction, useResource } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import { ActionFeedback, ResourceState } from "./components";
import { useProviderContext } from "./ProviderContext";
import { providerResources } from "./resources";

export function InternalProviderOnboarding() {
  const { userID, refresh } = useProviderContext();
  const eligible = useResource(providerClient.listInternalProviderZonities, { key: providerResources.internalProviderZonities });
  const action = useAction();
  const [zonityID, setZonityID] = useState("");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const selected = eligible.data?.find((zonity) => zonity.id === zonityID);
  const canSave = !!selected && !!name.trim() && !eligible.refreshing && !eligible.error && !action.working;

  return <Card title="Create an internal provider" subtitle="Choose a Zonity where your administrator role is verified.">
    <ResourceState {...eligible} label="eligible Zonities" />
    {eligible.data?.length === 0 && !eligible.error && !eligible.refreshing && <>
      <p>No Zonities are currently eligible for internal provider setup.</p>
      {userID && <>
        <p>Share your account reference with your appliance administrator to request a Zonity administrator assignment.</p>
        <dl className="workspace-details"><div><dt>Your account reference</dt><dd>{userID}</dd></div></dl>
      </>}
      <button className="button button--secondary" type="button" onClick={() => void eligible.retry()}>Check again</button>
    </>}
    {!!eligible.data?.length && <form className="workspace-form" onSubmit={(event) => {
      event.preventDefault();
      if (!canSave) return;
      const request = { zonity_id: selected.id, name: name.trim(), description: description.trim() || undefined };
      void action.run(() => providerClient.createInternalProvider(request), () => {
        setZonityID("");
        setName("");
        setDescription("");
        return Promise.all([refresh(), eligible.retry()]);
      }, "Internal provider saved.", () => Promise.all([refresh(), eligible.retry()]));
    }}>
      <label className="workspace-field">Zonity
        <select className="workspace-input" value={selected?.id ?? ""} onChange={(event) => setZonityID(event.target.value)} required disabled={action.working || eligible.refreshing || !!eligible.error}>
          <option value="">Choose an eligible Zonity</option>
          {eligible.data.map((zonity) => <option key={zonity.id} value={zonity.id}>{zonity.name}</option>)}
        </select>
      </label>
      <label className="workspace-field">Provider name
        <input className="workspace-input" value={name} onChange={(event) => setName(event.target.value)} required maxLength={160} disabled={action.working} />
      </label>
      <label className="workspace-field">Description (optional)
        <textarea className="workspace-input" value={description} onChange={(event) => setDescription(event.target.value)} rows={3} maxLength={2000} disabled={action.working} />
      </label>
      <button className="button button--primary" type="submit" disabled={!canSave}>Create internal provider</button>
    </form>}
    <ActionFeedback {...action} />
  </Card>;
}
