import React, { useState } from "react";
import { Card, EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useOfferingCatalog } from "./useOfferingCatalog";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import type { CatalogOffering } from "../../offerings/contracts";

export function OperatorOfferingCatalogPage() {
  const { catalog, action, save } = useOfferingCatalog();
  const [changes, setChanges] = useState<Record<string, boolean>>({});
  const [baseline, setBaseline] = useState<CatalogOffering[]>();
  const entries = (baseline || catalog.data)?.map((item) => ({ ...item, enabled: changes[item.slug] ?? item.enabled }));
  const dirty = entries?.some((item, index) => item.enabled !== (baseline || catalog.data)?.[index].enabled);
  const baselineChanged = !!baseline && baseline.some((item) => catalog.data?.find((saved) => saved.slug === item.slug)?.version !== item.version);
  const permitted = !catalog.error && entries?.every((item) => {
    const saved = catalog.data?.find((entry) => entry.slug === item.slug);
    return saved && (item.enabled === saved.enabled || saved.authorized_actions.includes("set_availability"));
  });
  function reload() { void catalog.retry(); }
  return <Card title="Platform offerings" subtitle="Save operator availability as one versioned catalog replacement.">
    <ResourceState {...catalog} retry={reload} label="offering catalog" />
    {baselineChanged && <p role="alert">The saved catalog changed. Your edits are retained. <button className="button button--secondary" type="button" onClick={() => setBaseline(catalog.data)}>Keep edits on latest catalog</button></p>}
    {entries && (entries.length ? <><div className="workspace-list">{entries.map((item) => <div key={item.slug} className="workspace-resource workspace-resource__heading"><div><strong>{item.name}</strong><p>{item.description}</p><p>{item.slug}</p></div><ToggleSwitch name={item.name} enabled={item.enabled} disabled={action.working || !item.authorized_actions.includes("set_availability")} onChange={() => { setBaseline((current) => current || catalog.data); setChanges((current) => ({ ...current, [item.slug]: !item.enabled })); }} /></div>)}</div><div className="workspace-save-bar"><p>{dirty ? "Unsaved changes" : "Catalog is up to date"}</p><button className="button button--primary" type="button" disabled={!dirty || !permitted || action.working || baselineChanged} onClick={() => void save(entries.map(({ slug, enabled, version }) => ({ slug, enabled, version })), () => { setChanges({}); setBaseline(undefined); })}>Save service catalog</button></div></> : <EmptyState message="No platform offerings are available." />)}
    <ActionFeedback {...action} />
    {action.error && <button className="button button--secondary" type="button" onClick={reload}>Reload catalog</button>}
  </Card>;
}
