import { useEffect, useId, useRef, useState } from "react";
import { Card } from "../../components";
import { ActionFeedback, ReadOnlyNotice } from "./components";
import { InternalProviderOnboarding } from "./InternalProviderOnboarding";
import { useProviderContext } from "./ProviderContext";
import { useProviderProfile } from "./useProfile";

export function ProviderProfilePage() {
  const { providerCount, hasExternalProvider } = useProviderContext();
  const [setup, setSetup] = useState<"internal" | "external">();
  const creatingExternal = setup === "external" && !hasExternalProvider;
  const showOnboarding = setup === "internal";
  const editor = useProviderProfile(creatingExternal);
  const { provider, action } = editor;
  const onboardingID = useId();
  const showProfile = !!provider || creatingExternal || (providerCount === 0 && !showOnboarding);

  return <section className="provider-workspace">
    <h1>{creatingExternal ? "External provider setup" : provider?.name || "Provider workspace"}</h1>
    <ProviderProfileEditor key={provider?.id ?? "new"} visible={showProfile} {...editor} />
    {!creatingExternal && !provider && providerCount > 0 && <p>Choose a provider to view its profile.</p>}
    <div className="workspace-actions">
      {!creatingExternal && <button className="button button--secondary" type="button" aria-expanded={showOnboarding} aria-controls={onboardingID}
        disabled={action.working} onClick={() => setSetup(showOnboarding ? undefined : "internal")}>
        {showOnboarding ? (providerCount === 0 ? "Back to external provider setup" : "Close internal provider setup") : "Set up an internal provider"}
      </button>}
      {providerCount > 0 && !hasExternalProvider && !showOnboarding && <button className="button button--secondary" type="button"
        disabled={action.working} onClick={() => setSetup(creatingExternal ? undefined : "external")}>
        {creatingExternal ? "Cancel external provider setup" : "Set up an external provider"}
      </button>}
    </div>
    <div id={onboardingID} hidden={!showOnboarding}>{showOnboarding && <InternalProviderOnboarding />}</div>
  </section>;
}

function ProviderProfileEditor({ provider, canManage, action, save, visible }: ReturnType<typeof useProviderProfile> & { visible: boolean }) {
  const [name, setName] = useState(provider?.name || "");
  const [description, setDescription] = useState(provider?.description || "");
  const baseline = useRef({ name: provider?.name || "", description: provider?.description || "" });
  useEffect(() => {
    const previous = baseline.current;
    const next = { name: provider?.name || "", description: provider?.description || "" };
    setName((current) => current === previous.name ? next.name : current);
    setDescription((current) => current === previous.description ? next.description : current);
    baseline.current = next;
  }, [provider?.name, provider?.description]);

  if (!visible) return null;
  const internal = provider?.provider_type === "internal";
  return <Card title={provider ? "Provider profile" : "Complete your provider profile"}
      subtitle={provider ? "Business identity is independent of offerings and tools." : "Add your business details. No approval is required."}>
      {provider && <>
        <dl className="workspace-details">
          <div><dt>Provider type</dt><dd>{internal ? "Internal provider" : "External provider"}</dd></div>
          {internal && <div>
            <dt>Managed Zonities</dt>
            <dd>{provider.managed_zonities?.length ? <ul className="m-0 grid list-none gap-1 p-0">
              {provider.managed_zonities.map((zonity) => <li key={zonity.id}>{zonity.name}</li>)}
            </ul> : "No managed Zonities."}</dd>
          </div>}
        </dl>
        <ReadOnlyNotice canManage={canManage} />
      </>}
      <form className="workspace-form" onSubmit={(event) => {
        event.preventDefault();
        if (provider && !canManage) return;
        void save({ name: name.trim(), description: description.trim() }, (saved) => {
          setName((current) => current === name ? saved.name : current);
          setDescription((current) => current === description ? saved.description || "" : current);
        });
      }}>
        <label className="workspace-field">Business or provider name
          <input className="workspace-input" value={name} onChange={(event) => setName(event.target.value)} required maxLength={160} readOnly={!!provider && !canManage} />
        </label>
        <label className="workspace-field">Description
          <textarea className="workspace-input" value={description} onChange={(event) => setDescription(event.target.value)} rows={3} maxLength={2000} readOnly={!!provider && !canManage} />
        </label>
        {(!provider || canManage) && <button className="button button--primary" type="submit" disabled={action.working || !name.trim()}>Save provider profile</button>}
      </form>
      <ActionFeedback {...action} />
    </Card>;
}
