import { useState, type FormEvent } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import type { ProviderZonitySearch } from "../provider/api/types";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, type MenuItem, type Zonity } from "./api";

function itemLabel(item: MenuItem) {
  return item.variant ? `${item.name} · ${item.variant}` : item.name;
}

export function ProviderMenuZonities({ provider, items, saving, onSave, search }: {
  provider: string; items: MenuItem[]; saving: boolean; onSave: (item: MenuItem) => void; search?: ProviderZonitySearch;
}) {
  const [itemID, setItemID] = useState("");
  const selected = items.length === 1 ? items[0] : items.find(item => item.id === itemID);
  if (!items.length) return <p>Add an item in the menu to choose where it is available.</p>;
  return <>
    {items.length > 1 && <label className="workspace-field">Menu item
      <select className="workspace-input" value={selected?.id ?? ""} disabled={saving} onChange={event => setItemID(event.target.value)}>
        <option value="">Choose an item</option>
        {items.map(item => <option key={item.id} value={item.id}>{itemLabel(item)}</option>)}
      </select>
    </label>}
    {selected && <CoverageEditor key={selected.id} provider={provider} item={selected} saving={saving} onSave={onSave} search={search} />}
  </>;
}

function CoverageEditor({ provider, item, saving, onSave, search }: {
  provider: string; item: MenuItem; saving: boolean; onSave: (item: MenuItem) => void; search?: ProviderZonitySearch;
}) {
  const existing = item.zonities ?? [];
  const [draft, setDraft] = useState<{ version: number; zones: string[] }>();
  const zones = draft?.version === item.version ? draft.zones : existing;
  const changed = zones.length !== existing.length || zones.some(zone => !existing.includes(zone));
  const missingRequiredZonity = item.published && !zones.length;
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!saving && changed && !missingRequiredZonity) onSave({ ...item, zonities: zones });
  }
  return <form className="offering-menu-product offering-menu-stack" onSubmit={submit}>
    <h2>{itemLabel(item)}</h2>
    <fieldset className="offering-menu-stack offering-menu-fields" disabled={saving}>
      {search ? <ZonityPicker provider={provider} search={search} saved={existing} selected={zones} onChange={zones => setDraft({ version: item.version, zones })} /> : <>
        <SelectedZonities selected={zones} names={new Map()} onChange={zones => setDraft({ version: item.version, zones })} />
        <ResourceLink href="/provider/settings/zonities">Set a service location and search range</ResourceLink>
      </>}
      {missingRequiredZonity && <p>Pause this item in the menu before removing its last zonity.</p>}
      <div><button type="submit" className="button button--primary" disabled={!changed || missingRequiredZonity}>Save zonities</button></div>
    </fieldset>
  </form>;
}

type CoverageSelection = { selected: string[]; onChange: (zones: string[]) => void };

function SelectedZonities({ selected, onChange, names }: CoverageSelection & { names: Map<string, string> }) {
  if (!selected.length) return null;
  return <ul className="offering-menu-list" aria-label="Zonities served">{selected.map(id => {
    const name = names.get(id) ?? "Zonity";
    return <li key={id} className="offering-menu-row">
      <span>{name}</span>
      <button type="button" className="button button--secondary" aria-label={`Remove ${name}`} onClick={() => onChange(selected.filter(zone => zone !== id))}>Remove</button>
    </li>;
  })}</ul>;
}

function ZonityPicker({ provider, search, saved, selected, onChange }: CoverageSelection & {
  provider: string; search: ProviderZonitySearch; saved: string[];
}) {
  const { latitude, longitude, radius_km: radius } = search;
  const resource = useResource(signal => commerceAPI.nearbyZonities(provider, 0, saved, signal), {
    key: ["provider", "nearby-menu-zonities", provider, latitude, longitude, radius, saved.join(",")],
    staleTime: 0
  });
  const [more, setMore] = useState<{ first: typeof resource.data; zones: Zonity[] }>();
  const action = useAction();
  const pages = [...resource.data?.zonities ?? [], ...(more && more.first === resource.data ? more.zones : [])];
  const options = [...new Map(pages.map(zone => [zone.id, zone])).values()];
  const names = new Map([...resource.data?.selected ?? [], ...options].map(zone => [zone.id, zone.name]));
  function loadMore() {
    const first = resource.data;
    void action.run(() => commerceAPI.nearbyZonities(provider, pages.length, saved), next => {
      setMore(previous => ({ first, zones: [...(previous && previous.first === first ? previous.zones : []), ...next.zonities] }));
    }, "");
  }
  return <div className="offering-menu-stack">
    <SelectedZonities selected={selected} names={names} onChange={onChange} />
    <div className="workspace-actions">
      <strong>Nearby zonities · {resource.data?.radius_km ?? radius} km</strong>
      <ResourceLink href="/provider/settings/zonities">Search settings</ResourceLink>
    </div>
    <ResourceState {...resource} label="nearby zonities" />
    {options.filter(zone => !selected.includes(zone.id)).map(zone => <button key={zone.id} type="button" className="button button--secondary" disabled={selected.length >= 100} onClick={() => onChange([...selected, zone.id])}>
      Add {zone.name}{zone.distance_km === undefined ? "" : ` · ${zone.distance_km.toFixed(1)} km`}
    </button>)}
    {resource.data && pages.length < resource.data.total && <div><button type="button" className="button button--secondary" disabled={action.working || resource.refreshing} onClick={loadMore}>More zonities</button></div>}
    {resource.data?.total === 0 && !resource.error && <p>No zonities in this search range.</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </div>;
}
