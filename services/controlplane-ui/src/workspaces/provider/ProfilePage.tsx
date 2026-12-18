import { useEffect, useRef, useState } from "react";
import type { MapLocation } from "../../components/LocationMap";
import { customerWorkspaceHref } from "../../lib/workspace";
import type { ProviderType } from "../../offerings/contracts";
import { useAction, useResource } from "../../platform/useResource";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { providerClient } from "./api/provider";
import type { ProviderSummary } from "./api/types";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderContext } from "./ProviderContext";
import { ProviderZonityLocation } from "./ProviderZonityLocation";
import { providerResources } from "./resources";

export function ProviderProfilePage() {
  const { provider, providerCount } = useProviderContext();
  const [adding, setAdding] = useState(false);
  const creating = adding || providerCount === 0;
  return <section className="workspace-page">
    <WorkspacePageHeading title="Profile">
      {!creating && <button type="button" className="button button--secondary" onClick={() => setAdding(true)}>Add provider</button>}
    </WorkspacePageHeading>
    {creating
      ? <ProviderProfileForm key="new" onCancel={adding ? () => setAdding(false) : undefined} onCreated={() => setAdding(false)} />
      : !provider
        ? <p>Choose a provider to view its profile.</p>
        : provider.provider_type === "internal"
          ? <dl className="workspace-resource workspace-details">
            <div><dt>Name</dt><dd>{provider.name}</dd></div>
            <div><dt>Provider type</dt><dd>Internal provider</dd></div>
            {!!provider.managed_zonities?.length &&
              <div><dt>Managed Zonity</dt><dd>{provider.managed_zonities.map(zone => zone.name).join(", ")}</dd></div>}
          </dl>
          : <ProviderProfileForm key={provider.id} provider={provider} />}
  </section>;
}

function ProviderProfileForm({ provider, onCancel, onCreated }: {
  provider?: ProviderSummary;
  onCancel?: () => void;
  onCreated?: () => void;
}) {
  const { canManage, hasExternalProvider, refresh, updateProfile } = useProviderContext();
  const action = useAction();
  const [name, setName] = useState(provider?.name ?? "");
  const [description, setDescription] = useState(provider?.description ?? "");
  const [type, setType] = useState<ProviderType>(hasExternalProvider ? "internal" : "external");
  const [location, setLocation] = useState<MapLocation>();
  const [zonityID, setZonityID] = useState("");
  const [offset, setOffset] = useState(0);
  const baseline = useRef({ name: provider?.name ?? "", description: provider?.description ?? "" });
  useEffect(() => {
    const previous = baseline.current;
    const next = { name: provider?.name ?? "", description: provider?.description ?? "" };
    setName(current => current === previous.name ? next.name : current);
    setDescription(current => current === previous.description ? next.description : current);
    baseline.current = next;
  }, [provider?.name, provider?.description]);

  const choosingZonity = !provider && type === "internal";
  const searchLocation = choosingZonity ? location : undefined;
  const eligible = useResource(signal => searchLocation ? providerClient.listInternalProviderZonities(searchLocation, offset, signal) : Promise.resolve({ zonities: [] }), {
    key: searchLocation ? [...providerResources.internalProviderZonities, searchLocation.latitude, searchLocation.longitude, offset] : ["provider", "profile-no-zonity"],
  });
  const page = eligible.data;
  const previousOffset = page?.previous_offset;
  const nextOffset = page?.next_offset;
  const hasAdjacentPage = previousOffset !== undefined || nextOffset !== undefined;
  const selected = page?.zonities.find(zonity => zonity.id === zonityID);
  const pageBusy = action.working || eligible.loading || eligible.refreshing || !!eligible.error;
  function changePage(newOffset: number) {
    setZonityID("");
    setOffset(newOffset);
  }
  const readOnly = Boolean(provider && !canManage);
  const canSave = !readOnly && !action.working &&
    (choosingZonity ? !!selected && !pageBusy : Boolean(name.trim()));

  return <>
    {provider && <ReadOnlyNotice canManage={canManage} />}
    <form className="workspace-form workspace-resource" onSubmit={event => {
      event.preventDefault();
      if (!canSave) return;
      const profile = { name: name.trim(), description: description.trim() };
      const save = () => {
        if (choosingZonity && selected) return providerClient.createProvider({ provider_type: "internal", zonity_id: selected.id });
        if (provider) return providerClient.updateProvider(provider.id, profile);
        return providerClient.createProvider(profile);
      };
      void action.run(save, saved => {
        if (provider) {
          setName(current => current === name ? saved.name : current);
          setDescription(current => current === description ? saved.description ?? "" : current);
          updateProfile(saved);
        } else {
          onCreated?.();
          return Promise.all([
            refresh(choosingZonity ? saved.id : undefined),
            choosingZonity && eligible.invalidate([providerResources.internalProviderZonities], false),
          ]);
        }
      }, choosingZonity ? "Request approved." : "Provider profile saved.",
      choosingZonity ? () => Promise.all([refresh(), eligible.retry()]) : () => refresh());
    }}>
      {!provider && <label className="workspace-field">Provider type
        <select className="workspace-input" value={type} disabled={action.working} onChange={event => {
          setType(event.target.value === "internal" ? "internal" : "external");
          setZonityID("");
        }}>
          <option value="external" disabled={hasExternalProvider}>External provider</option>
          <option value="internal">Internal provider</option>
        </select>
      </label>}
      {!choosingZonity && <>
        <label className="workspace-field">Name
          <input className="workspace-input" value={name} onChange={event => setName(event.target.value)} required maxLength={160} readOnly={readOnly} />
        </label>
        <label className="workspace-field">Description (optional)
          <textarea className="workspace-input" value={description} onChange={event => setDescription(event.target.value)} rows={3} maxLength={2000} readOnly={readOnly} />
        </label>
      </>}
      {provider && <dl className="workspace-details">
        <div><dt>Provider type</dt><dd>External provider</dd></div>
      </dl>}
      {choosingZonity && <>
        <p className="workspace-muted">Sign in to the customer app with the same mobile number. Return here once your Zonity membership is active.</p>
        <div className="workspace-actions">
          <a className="workspace-inline-link" href={customerWorkspaceHref("/app/discover")} target="_blank" rel="noreferrer">Find and join a Zonity (new tab)</a>
        </div>
        <ProviderZonityLocation location={location} disabled={action.working} onChange={next => {
          if (offset === 0 && next.latitude === location?.latitude && next.longitude === location.longitude) {
            void eligible.retry();
            return;
          }
          changePage(0);
          setLocation(next);
        }} />
        {searchLocation && <ResourceState {...eligible} label="Zonities" empty={page?.zonities.length === 0
          ? (hasAdjacentPage ? "No available Zonities on this page." : "No nearby Zonities available to manage. Only Zonities you’ve joined that are open to a new internal provider appear here.") : undefined} />}
        {searchLocation && page && !eligible.error && <div className="workspace-actions">
          <button type="button" className="button button--secondary" aria-disabled={pageBusy || undefined}
            onClick={() => { if (!pageBusy) void eligible.retry(); }}>Check again</button>
        </div>}
        {searchLocation && !!page?.zonities.length && <label className="workspace-field">Managed Zonity
          <select className="workspace-input" required value={selected?.id ?? ""} disabled={pageBusy}
            onChange={event => setZonityID(event.target.value)}>
            <option value="">Choose a Zonity</option>
            {page.zonities.map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
          </select>
        </label>}
        {searchLocation && hasAdjacentPage &&
          <div className="workspace-actions">
            {previousOffset !== undefined && <button type="button" className="button button--secondary"
              disabled={pageBusy} onClick={() => changePage(previousOffset)}>Previous Zonities</button>}
            {nextOffset !== undefined && <button type="button" className="button button--secondary"
              disabled={pageBusy} onClick={() => changePage(nextOffset)}>More Zonities</button>}
          </div>}
      </>}
      <div className="workspace-actions">
        {!readOnly && <button className="button button--primary" type="submit" disabled={!canSave}>{choosingZonity ? "Request to manage" : "Save provider profile"}</button>}
        {onCancel && <button className="button button--secondary" type="button" disabled={action.working} onClick={onCancel}>Cancel</button>}
      </div>
      <ActionFeedback {...action} />
    </form>
  </>;
}
