import React, { createContext, useContext, useEffect, useState } from "react";
import { ResourceClient } from "./resources";
import { viewSyncStore } from "../lib/viewSync";
import { captureAuthSession, isAuthSessionCurrent } from "../auth";

const Context = createContext<ResourceClient | undefined>(undefined);
function createClient(audience?: string) {
  const generation = captureAuthSession().generation;
  const bearer = audience?.startsWith("console:") || audience?.startsWith("operator:");
  return new ResourceClient(undefined, () => !bearer || isAuthSessionCurrent(generation));
}
/** Mounted once per authenticated audience; replacing the boundary clears data. */
export function ResourceBoundary(props: { children: React.ReactNode; audience?: string }) {
  const [{ client, generation }, setScope] = useState(() => ({ client: createClient(props.audience), generation: 0 }));
  useEffect(() => {
    const replace = () => { client.dispose(); setScope((current) => ({ client: createClient(props.audience), generation: current.generation + 1 })); };
    const reset = (event: Event) => { if ((event as CustomEvent).detail === props.audience) replace(); };
    window.addEventListener("zon-resource-session", reset);
    const storage = (event: StorageEvent) => {
      if ((props.audience?.startsWith("console:") || props.audience?.startsWith("operator:")) && (!event.key || event.key === "appliance.controlplane-ui.auth")) replace();
    };
    window.addEventListener("storage", storage);
    const detach = client.attach(props.audience, replace);
    return () => { window.removeEventListener("zon-resource-session", reset); window.removeEventListener("storage", storage); detach(); };
  }, [client, props.audience]);
  useEffect(() => viewSyncStore.subscribe(() => {
    const event = viewSyncStore.getSnapshot().last;
    if (event) void client.invalidate([...(event.resources || []), ...(event.tags || []).map((tag) => ["console", tag]), ...(event.regions.includes("shell.alerts") ? [["console", "notifications"]] : [])]);
  }), [client]);
  return <Context.Provider key={generation} value={client}>{props.children}</Context.Provider>;
}
export const useResourceClient = () => useContext(Context);
