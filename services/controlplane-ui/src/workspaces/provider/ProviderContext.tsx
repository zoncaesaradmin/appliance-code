import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { providerClient } from "./api/provider";
import type { ProviderSummary } from "./api/types";
import { ResourceState } from "./components";
import { useResource } from "../../platform/useResource";
import "./provider.css";

type ActiveProvider = { provider?: ProviderSummary; role?: string; canManage: boolean; refresh: () => void };
const Context = createContext<ActiveProvider | undefined>(undefined);

export function ProviderContextBoundary(props: { children: React.ReactNode }) {
  // Selection is scoped to this mounted, authenticated shell, never browser storage.
  const [selection, setSelection] = useState<string>();
  const [choices, setChoices] = useState<ProviderSummary[]>([]);
  const resource = useResource(useCallback((signal: AbortSignal) => providerClient.getProviderContext(selection, signal), [selection]));
  useEffect(() => {
    if (resource.data) setChoices(resource.data.providers);
  }, [resource.data]);
  const providers = resource.data?.providers ?? choices;
  const selectedID = resource.data?.selected_provider_id;
  const provider = selectedID ? providers.find((item) => item.id === selectedID) : providers.length === 1 ? providers[0] : undefined;
  const unresolved = !!resource.data && (!!(selectedID && !provider) || !!(selection && selectedID !== selection) || (providers.length > 1 && !provider));
  const role = provider ? resource.data?.role : undefined;
  return <>
    {(providers.length > 1 || unresolved || selection !== undefined) && <label className="workspace-field">Provider
      <select className="workspace-input" value={providers.some((item) => item.id === (selection ?? selectedID)) ? selection ?? selectedID : ""} onChange={(event) => setSelection(event.target.value || undefined)}>
        <option value="">Choose a provider</option>
        {providers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select>
    </label>}
    <ResourceState {...resource} label="provider context" />
    {unresolved && <p role="alert">Provider context is ambiguous or incomplete. Choose a provider to resolve its scoped role before continuing.</p>}
    {(unresolved || (resource.error && selection !== undefined)) && <button type="button" className="button button--secondary" onClick={() => { setSelection(undefined); resource.retry(); }}>Reload providers</button>}
    {resource.data && !unresolved && <Context.Provider value={{ provider, role, canManage: !!provider?.active && role === "provider-admin", refresh: resource.retry }}>{props.children}</Context.Provider>}
  </>;
}

export function useProviderContext(): ActiveProvider {
  const value = useContext(Context);
  if (!value) throw new Error("Provider pages require the provider shell context.");
  return value;
}
