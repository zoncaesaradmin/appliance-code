import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { providerClient } from "./api/provider";
import type { ProviderSettings, ProviderSummary } from "./api/types";
import { ResourceState } from "./components";
import { useResource } from "../../platform/useResource";
import "./provider.css";
import { providerResources } from "./resources";
import { useResourceClient } from "../../platform/ResourceBoundary";

type ActiveProvider = { provider?: ProviderSummary; providerCount: number; hasExternalProvider: boolean; userID: string; role?: string; canManage: boolean; refresh: (newProviderID?: string) => Promise<unknown>; updateProfile: (profile: ProviderSummary) => void; updateSettings: (id: string, settings: ProviderSettings) => void };
const Context = createContext<ActiveProvider | undefined>(undefined);

export function ProviderContextBoundary(props: {
  children: React.ReactNode;
  initialProviderID?: string;
  onSelectProvider?: (id?: string) => void;
  allowUnselectedProvider?: boolean;
  layout?: (content: React.ReactNode, account: { provider?: ProviderSummary; role?: string; canManage: boolean; hasProviders: boolean }) => React.ReactNode;
}) {
  // A returning link can request a scope. The backend verifies it for this shell.
  const [chosen, setChosen] = useState({ address: props.initialProviderID, id: props.initialProviderID });
  const selection = props.initialProviderID !== chosen.address && props.initialProviderID !== undefined ? props.initialProviderID : chosen.id;
  useEffect(() => {
    if (props.initialProviderID) setChosen({ address: props.initialProviderID, id: props.initialProviderID });
  }, [props.initialProviderID]);
  function setSelection(id?: string) {
    setChosen({ address: props.initialProviderID, id });
    props.onSelectProvider?.(id);
  }
  const [choices, setChoices] = useState<ProviderSummary[]>([]);
  const cache = useResourceClient();
  const resource = useResource(useCallback((signal: AbortSignal) => providerClient.getProviderContext(selection, signal), [selection]), { key: providerResources.context(selection) });
  useEffect(() => {
    if (resource.data) setChoices(resource.data.providers);
  }, [resource.data]);
  const providers = resource.data?.providers ?? choices;
  const hasExternalProvider = providers.some((item) => item.provider_type !== "internal");
  const selectedID = resource.data?.selected_provider_id;
  const provider = selectedID ? providers.find((item) => item.id === selectedID) : providers.length === 1 ? providers[0] : undefined;
  const inconsistent = !!resource.data && (!!(selectedID && !provider) || !!(selection && selectedID !== selection));
  const needsSelection = !!resource.data && providers.length > 1 && !provider && !inconsistent;
  const unresolved = inconsistent || needsSelection;
  const role = provider ? resource.data?.role : undefined;
  const canManage = !unresolved && !!provider?.active && role === "provider-admin" && !resource.refreshing && !resource.error;
  function updateProfile(saved: ProviderSummary) {
    // Other cached selections contain profile summaries too. Keep them lazy,
    // but do not allow a warm selection to revive an older business name.
    void resource.invalidate([providerResources.contexts], false, false);
    resource.update((current) => ({ ...current, providers: current.providers.map((item) => item.id === saved.id ? saved : item) }));
  }
  function updateSettings(id: string, settings: ProviderSettings) {
    void resource.invalidate([providerResources.contexts], false, false);
    resource.update(current => ({ ...current, providers: current.providers.map(item => item.id === id ? { ...item, settings } : item) }));
  }
  async function refresh(newProviderID?: string) {
    if (newProviderID && providers.length > 0 && cache) {
      await cache.invalidate([providerResources.contexts], false);
      setSelection(newProviderID);
      return;
    }
    return cache ? cache.invalidate([providerResources.contexts]) : resource.retry();
  }
  const content = <>
    {(providers.length > 1 || unresolved) && <label className="workspace-field">Provider
      <select className="workspace-input" value={providers.some((item) => item.id === (selection ?? selectedID)) ? selection ?? selectedID : ""} onChange={(event) => setSelection(event.target.value || undefined)}>
        <option value="">Choose a provider</option>
        {providers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select>
    </label>}
    <ResourceState {...resource} label="provider context" />
    {inconsistent && <p role="alert">Provider context is incomplete. Choose a provider to continue.</p>}
    {needsSelection && !props.allowUnselectedProvider && <p>Choose a provider to open its workspace.</p>}
    {(inconsistent || (resource.error && selection !== undefined)) && <button type="button" className="button button--secondary" onClick={() => { if (selection === undefined) void resource.retry(); else { void resource.invalidate([providerResources.contexts], false); setSelection(undefined); } }}>Reload providers</button>}
    {resource.data && !inconsistent && (!needsSelection || props.allowUnselectedProvider) && <Context.Provider key={provider?.id || "unaffiliated"} value={{ provider, providerCount: providers.length, hasExternalProvider, userID: resource.data.user_id, role, canManage, refresh, updateProfile, updateSettings }}>{props.children}</Context.Provider>}
  </>;
  return props.layout ? props.layout(content, { provider: unresolved ? undefined : provider, role: unresolved ? undefined : role, canManage, hasProviders: providers.length > 0 }) : content;
}

export function useProviderContext(): ActiveProvider {
  const value = useContext(Context);
  if (!value) throw new Error("Provider pages require the provider shell context.");
  return value;
}
