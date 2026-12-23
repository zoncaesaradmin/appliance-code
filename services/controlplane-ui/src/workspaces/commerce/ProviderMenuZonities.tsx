import { useState, type FormEvent } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import { MoreZonities, ZonityChoiceButton } from "../../platform/components/ZonityPicker";
import type { ProviderZonitySearch } from "../provider/api/types";
import { FeedbackMessage, ResourceState } from "../../platform/components/AsyncFeedback";
import type { MenuItem } from "./api";
import { useNearbyProviderZonities } from "./useNearbyProviderZonities";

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
        <ResourceLink href="/provider/settings">Set a provider location and serving radius</ResourceLink>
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
  const { resource, options, hasMore, loadMore, loadingMore, pageError } = useNearbyProviderZonities(provider, search, saved);
  const names = new Map([...resource.data?.selected ?? [], ...options].map(zone => [zone.id, zone.name]));
  const available = options.filter(zone => !selected.includes(zone.id));
  return <div className="offering-menu-stack">
    <SelectedZonities selected={selected} names={names} onChange={onChange} />
    <div className="workspace-actions">
      <strong>Nearby zonities · {resource.data?.radius_km ?? search.radius_km} km</strong>
      <ResourceLink href="/provider/settings">Location settings</ResourceLink>
    </div>
    <ResourceState {...resource} label="nearby zonities" empty={resource.data?.total === 0 ? "No zonities in this search range." : undefined} />
    {!!available.length && <ul className="offering-menu-list zonity-choice-list" aria-label="Nearby Zonities">
      {available.map(zone => <li key={zone.id}>
        <ZonityChoiceButton zone={zone} add disabled={selected.length >= 100 || !!resource.error || resource.refreshing}
          onSelect={() => onChange([...selected, zone.id])} />
      </li>)}
    </ul>}
    {hasMore && !resource.error && <MoreZonities disabled={loadingMore || resource.refreshing} onClick={loadMore} />}
    {pageError && <FeedbackMessage tone="error">{pageError}</FeedbackMessage>}
  </div>;
}
