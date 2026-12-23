import { compareZonityNames } from "../../platform/components/ZonityPicker";
import { useEffect, useRef, useState } from "react";
import { navigate } from "../../lib/navigate";
import { customerWorkspaceHref } from "../../lib/workspace";
import type { ProviderType } from "../../offerings/contracts";
import { useAction, useResource } from "../../platform/useResource";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { providerClient } from "./api/provider";
import type { ProviderSummary } from "./api/types";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderContext } from "./ProviderContext";
import { providerResources } from "./resources";

export function ProviderProfilePage({ choosingWorkType = false }: { choosingWorkType?: boolean }) {
  const { provider, providerCount, hasExternalProvider } = useProviderContext();
  const [adding, setAdding] = useState(false);
  const creating = adding || providerCount === 0;
  const firstProfile = choosingWorkType && providerCount === 0;
  function handleCreated() {
    setAdding(false);
    if (firstProfile && window.location.pathname === "/provider/profile") navigate("/provider", true);
  }
  return <section className="workspace-page">
    <WorkspacePageHeading title="Profile">
      {!creating && <button type="button" className="button button--secondary" onClick={() => setAdding(true)}>
        {hasExternalProvider ? "Set up Zonity Admin Team" : "Become Provider"}
      </button>}
    </WorkspacePageHeading>
    {creating && providerCount === 0 && !firstProfile && <p><a href="/provider/office">Set up Zonity Admin Team</a></p>}
    {creating
      ? <ProviderProfileForm key="new" firstProfile={firstProfile} onCancel={adding ? () => setAdding(false) : undefined} onCreated={handleCreated} />
      : !provider
        ? <p>Choose a provider to view its profile.</p>
        : provider.provider_type === "internal"
          ? <dl className="workspace-resource workspace-details">
            <div><dt>Work type</dt><dd>Zonity Admin Team</dd></div>
            {!!provider.managed_zonities?.length &&
              <div><dt>{provider.managed_zonities.length === 1 ? "Zonity" : "Zonities"}</dt><dd>{provider.managed_zonities.map(zone => zone.name).join(", ")}</dd></div>}
          </dl>
          : <ProviderProfileForm key={provider.id} provider={provider} />}
  </section>;
}

function ProviderProfileForm({ provider, firstProfile = false, onCancel, onCreated }: {
  provider?: ProviderSummary;
  firstProfile?: boolean;
  onCancel?: () => void;
  onCreated?: () => void;
}) {
  const { canManage, hasExternalProvider, refresh, updateProfile } = useProviderContext();
  const action = useAction();
  const [name, setName] = useState(provider?.name ?? "");
  const [description, setDescription] = useState(provider?.description ?? "");
  const [type, setType] = useState<ProviderType | "">(firstProfile ? "" : hasExternalProvider ? "internal" : "external");
  const [zonityID, setZonityID] = useState("");
  const baseline = useRef({ name: provider?.name ?? "", description: provider?.description ?? "" });
  useEffect(() => {
    const previous = baseline.current;
    const next = { name: provider?.name ?? "", description: provider?.description ?? "" };
    setName(current => current === previous.name ? next.name : current);
    setDescription(current => current === previous.description ? next.description : current);
    baseline.current = next;
  }, [provider?.name, provider?.description]);

  const settingUpOffice = firstProfile && type === "internal";
  const choosingZonity = !provider && type === "internal" && !settingUpOffice;
  const showProfileFields = !!provider || type === "external";
  const eligible = useResource(signal => choosingZonity ? providerClient.listInternalProviderZonities(signal) : Promise.resolve(null), {
    key: choosingZonity ? providerResources.internalProviderZonities : ["provider", "profile-no-zonity"],
    staleTime: 0,
  });
  const page = eligible.data;
  const onlyZonity = page?.zonities.length === 1 ? page.zonities[0] : undefined;
  const selected = onlyZonity ?? page?.zonities.find(zonity => zonity.id === zonityID);
  const pageBusy = action.working || eligible.loading || eligible.refreshing || !!eligible.error;
  const readOnly = Boolean(provider && !canManage);
  const canSave = !readOnly && !action.working &&
    (choosingZonity ? !!selected && !pageBusy : showProfileFields && Boolean(name.trim()));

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
      {!provider && <label className="workspace-field">Work type
        <select className="workspace-input" value={type} disabled={action.working} onChange={event => {
          setType(event.target.value === "internal" ? "internal" : "external");
          setZonityID("");
        }}>
          {firstProfile && <option value="" disabled>Choose a work type</option>}
          <option value="external" disabled={hasExternalProvider}>Service Provider</option>
          <option value="internal">Zonity Admin Team</option>
        </select>
      </label>}
      {showProfileFields && <>
        <label className="workspace-field">Name
          <input className="workspace-input" value={name} onChange={event => setName(event.target.value)} required maxLength={160} readOnly={readOnly} />
        </label>
        <label className="workspace-field">Description (optional)
          <textarea className="workspace-input" value={description} onChange={event => setDescription(event.target.value)} rows={3} maxLength={2000} readOnly={readOnly} />
        </label>
      </>}
      {provider && <dl className="workspace-details">
        <div><dt>Work type</dt><dd>Service Provider</dd></div>
      </dl>}
      {choosingZonity && <>
        <ResourceState {...eligible} label="Zonity membership" empty={page?.zonities.length === 0
          ? (page.has_active_membership ? "To request access, you need an active Resident membership in a Zonity available to manage." : "Join a Zonity as a resident using the same mobile number, then check again.")
          : undefined} />
        {!pageBusy && page?.has_active_membership === false && <div className="workspace-actions">
          <a className="workspace-inline-link" href={customerWorkspaceHref("/app/discover")} target="_blank" rel="noreferrer">Find and join a Zonity (new tab)</a>
        </div>}
        {onlyZonity && <p aria-live="polite">You are a resident of <strong>{onlyZonity.name}</strong>.</p>}
        {page && page.zonities.length > 1 && <label className="workspace-field">Zonity where you are a resident
          <select className="workspace-input" required value={selected?.id ?? ""} disabled={pageBusy}
            onChange={event => setZonityID(event.target.value)}>
            <option value="">Choose a Zonity</option>
            {[...page.zonities].sort(compareZonityNames).map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
          </select>
        </label>}
        {page && !eligible.error && <div className="workspace-actions">
          <button type="button" className="button button--secondary" aria-disabled={pageBusy || undefined}
            onClick={() => { if (!pageBusy) void eligible.retry(); }}>Check again</button>
        </div>}
      </>}
      {settingUpOffice && <div className="workspace-actions">
        <a className="button button--primary" href="/provider/office">Set up Zonity Admin Team</a>
      </div>}
      {(showProfileFields || choosingZonity || onCancel) && <div className="workspace-actions">
        {!readOnly && <button className="button button--primary" type="submit" disabled={!canSave}>{choosingZonity ? "Request to manage" : "Save provider profile"}</button>}
        {onCancel && <button className="button button--secondary" type="button" disabled={action.working} onClick={onCancel}>Cancel</button>}
      </div>}
      <ActionFeedback {...action} temporarySuccess />
    </form>
  </>;
}
