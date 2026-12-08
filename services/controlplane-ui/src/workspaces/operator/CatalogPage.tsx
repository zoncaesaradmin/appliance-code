import React, { useState } from "react";
import { Card, EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";

export function OperatorOfferingCatalogPage() {
  const catalog = useResource(operatorClient.listOfferingCatalog);
  const [changes, setChanges] = useState<Record<string, boolean>>({});
  const action = useAction();
  const entries = catalog.data?.map((item) => ({ ...item, enabled: changes[item.slug] ?? item.enabled }));
  const dirty = entries?.some((item, index) => item.enabled !== catalog.data?.[index].enabled);
  const permitted = entries?.every((item, index) => item.enabled === catalog.data?.[index].enabled || item.authorized_actions.includes("set_availability"));
  function reload() { setChanges({}); catalog.retry(); }
  return <Card title="Platform offerings" subtitle="Save operator availability as one versioned catalog replacement.">
    <ResourceState {...catalog} retry={reload} label="offering catalog" />
    {entries && (entries.length ? <><div className="workspace-list">{entries.map((item) => <div key={item.slug} className="workspace-resource workspace-resource__heading"><div><strong>{item.name}</strong><p>{item.description}</p><p>{item.slug}</p></div><ToggleSwitch name={item.name} enabled={item.enabled} disabled={action.working || !item.authorized_actions.includes("set_availability")} onChange={() => setChanges((current) => ({ ...current, [item.slug]: !item.enabled }))} /></div>)}</div><div className="workspace-save-bar"><p>{dirty ? "Unsaved changes" : "Catalog is up to date"}</p><button className="button button--primary" type="button" disabled={!dirty || !permitted || action.working} onClick={() => void action.run(() => operatorClient.updateOfferingCatalog(entries.map(({ slug, enabled, version }) => ({ slug, enabled, version }))), (saved) => { catalog.update(() => saved); setChanges({}); }, "Service catalog saved.")}>Save service catalog</button></div></> : <EmptyState message="No platform offerings are available." />)}
    <ActionFeedback {...action} />
    {action.error && <button className="button button--secondary" type="button" onClick={reload}>Reload catalog</button>}
  </Card>;
}
