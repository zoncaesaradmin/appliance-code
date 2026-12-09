import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { providerClient } from "./api/provider";
import type { ProviderSummary } from "./api/types";
import { ResourceState } from "./components";
import { useResource } from "../../platform/useResource";
import "./provider.css";
import { providerResources } from "./resources";
import { useResourceClient } from "../../platform/ResourceBoundary";

type ActiveProvider = { provider?: ProviderSummary; role?: string; canManage: boolean; refresh: () => Promise<unknown>; updateProfile: (profile: ProviderSummary) => void };
const Context = createContext<ActiveProvider | undefined>(undefined);

export function ProviderContextBoundary(props: {
  children: React.ReactNode;
  layout?: (content: React.ReactNode, account: { provider?: ProviderSummary; canManage: boolean }) => React.ReactNode;
}) {
  // Selection is scoped to this mounted, authenticated shell, never browser storage.
  const [selection, setSelection] = useState<string>();
  const [choices, setChoices] = useState<ProviderSummary[]>([]);
  const cache = useResourceClient();
  const resource = useResource(useCallback((signal: AbortSignal) => providerClient.getProviderContext(selection, signal), [selection]), { key: providerResources.context(selection) });
  useEffect(() => {
    if (resource.data) setChoices(resource.data.providers);
  }, [resource.data]);
  const providers = resource.data?.providers ?? choices;
  const selectedID = resource.data?.selected_provider_id;
  const provider = selectedID ? providers.find((item) => item.id === selectedID) : providers.length === 1 ? providers[0] : undefined;
  const unresolved = !!resource.data && (!!(selectedID && !provider) || !!(selection && selectedID !== selection) || (providers.length > 1 && !provider));
  const role = provider ? resource.data?.role : undefined;
  const canManage = !unresolved && !!provider?.active && role === "provider-admin" && !resource.refreshing && !resource.error;
  function updateProfile(saved: ProviderSummary) {
    // Other cached selections contain profile summaries too. Keep them lazy,
    // but do not allow a warm selection to revive an older business name.
    void resource.invalidate([providerResources.contexts], false, false);
    resource.update((current) => ({ ...current, providers: current.providers.map((item) => item.id === saved.id ? saved : item) }));
  }
  const content = <>
    {(providers.length > 1 || unresolved || selection !== undefined) && <label className="workspace-field">Provider
      <select className="workspace-input" value={providers.some((item) => item.id === (selection ?? selectedID)) ? selection ?? selectedID : ""} onChange={(event) => setSelection(event.target.value || undefined)}>
        <option value="">Choose a provider</option>
        {providers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select>
    </label>}
    <ResourceState {...resource} label="provider context" />
    {unresolved && <p role="alert">Provider context is ambiguous or incomplete. Choose a provider to resolve its scoped role before continuing.</p>}
    {(unresolved || (resource.error && selection !== undefined)) && <button type="button" className="button button--secondary" onClick={() => { if (selection === undefined) void resource.retry(); else { void resource.invalidate([providerResources.contexts], false); setSelection(undefined); } }}>Reload providers</button>}
    {resource.data && !unresolved && <Context.Provider key={provider?.id || "unaffiliated"} value={{ provider, role, canManage, refresh: () => cache ? cache.invalidate([providerResources.contexts]) : resource.retry(), updateProfile }}>{props.children}</Context.Provider>}
  </>;
  return props.layout ? props.layout(content, { provider: unresolved ? undefined : provider, canManage }) : content;
}

export function useProviderContext(): ActiveProvider {
  const value = useContext(Context);
  if (!value) throw new Error("Provider pages require the provider shell context.");
  return value;
}
