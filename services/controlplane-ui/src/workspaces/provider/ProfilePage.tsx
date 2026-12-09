import React, { useEffect, useRef, useState } from "react";
import { Card } from "../../components";
import { providerClient } from "./api/provider";
import { useProviderContext } from "./ProviderContext";
import { ActionFeedback, ReadOnlyNotice } from "./components";
import { useAction } from "../../platform/useResource";

export function ProviderProfilePage() {
  const { provider, canManage, refresh, updateProfile } = useProviderContext();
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
  const action = useAction();
  return <section className="provider-workspace"><h1>{provider?.name || "Provider workspace"}</h1><Card title={provider ? "Provider profile" : "Complete your provider profile"} subtitle={provider ? "Business identity is independent of offerings and tools." : "Add your business details. No approval is required."}>
    {provider && <ReadOnlyNotice canManage={canManage} />}
    <form className="workspace-form" onSubmit={(event) => {
      event.preventDefault();
      if (provider && !canManage) return;
      void action.run(() => provider ? providerClient.updateProvider(provider.id, { name: name.trim(), description: description.trim() }) : providerClient.createProvider({ name: name.trim(), description: description.trim() }), (saved) => {
        setName((current) => current === name ? saved.name : current);
        setDescription((current) => current === description ? saved.description || "" : current);
        if (provider) updateProfile(saved);
        else return refresh();
      }, "Provider profile saved.", refresh);
    }}>
      <label className="workspace-field">Business or provider name<input className="workspace-input" value={name} onChange={(event) => setName(event.target.value)} required maxLength={160} readOnly={!!provider && !canManage} /></label>
      <label className="workspace-field">Description<textarea className="workspace-input" value={description} onChange={(event) => setDescription(event.target.value)} rows={3} maxLength={2000} readOnly={!!provider && !canManage} /></label>
      {(!provider || canManage) && <button className="button button--primary" type="submit" disabled={action.working || !name.trim()}>Save provider profile</button>}
    </form><ActionFeedback {...action} />
  </Card></section>;
}
