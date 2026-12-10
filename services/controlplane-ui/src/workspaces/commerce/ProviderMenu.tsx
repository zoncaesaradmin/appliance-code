import { useRef, useState, type FormEvent } from "react";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, money, type MenuItem, type Zonity } from "./api";
import "./commerce.css";

function minorDigits(currency: string) {
  if (!/^[A-Z]{3}$/.test(currency)) return 2;
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

export function ProviderMenu({ provider, slug }: { provider: string; slug: string }) {
  const resource = useResource(signal => commerceAPI.providerMenu(provider, slug, signal), { key: ["provider", "menu", provider, slug] });
  const [editor, setEditor] = useState<{ item?: MenuItem; product?: MenuItem; priceOnly?: boolean }>();
  const action = useAction();
  const products = new Map<string, MenuItem[]>();
  for (const item of resource.data ?? []) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  function save(input: MenuItem) {
    void action.run(() => commerceAPI.saveItem(input), saved => {
      if (resource.data) resource.setData([...resource.data.filter(item => item.id !== saved.id), saved].map(item => item.product_id === saved.product_id ? { ...item, name: saved.name, description: saved.description } : item));
      setEditor(undefined);
    }, "Menu saved.", resource.retry);
  }
  return <section className="mobile-workspace__page offering-menu-stack">
    <header><h1>Offering menu</h1></header>
    <ResourceState {...resource} label="offering menu" />
    {resource.data && <>
      <div><button type="button" className="button button--primary" onClick={() => setEditor({})} disabled={action.working}>Add item</button></div>
      {!products.size && <p>Your menu is empty.</p>}
      {editor && <MenuEditor key={`${editor.item?.id ?? editor.product?.id ?? "new"}:${editor.priceOnly ? "price" : "full"}`} {...editor} provider={provider} slug={slug} disabled={action.working} onSave={save} onClose={() => setEditor(undefined)} />}
      <ul className="offering-menu-list">{[...products].map(([id, items]) => {
        const product = items.find(item => item.id === id) ?? items[0];
        return <li key={id} className="offering-menu-product">
          <div className="offering-menu-row"><div><h2>{product.name}</h2><p>{product.description}</p></div>
            <button type="button" className="button button--secondary" disabled={action.working} onClick={() => setEditor({ product })}>Add variant</button>
          </div>
          <ul className="offering-menu-list">{items.map(item => <li className="offering-menu-row" key={item.id}>
            <div><strong>{item.variant || "Standard"}</strong><div>{item.published ? "Published" : "Paused"}</div></div>
            <div className="offering-menu-quantity">
              <button type="button" className="button button--secondary" aria-label={`Edit price for ${item.name} ${item.variant}`.trim()} disabled={action.working} onClick={() => setEditor({ item, priceOnly: true })}>{money(item.price_minor, item.currency)}</button>
              <button type="button" className="button button--secondary" aria-label={`Edit ${item.name} ${item.variant}`.trim()} disabled={action.working} onClick={() => setEditor({ item })}>Edit</button>
              <button type="button" className="button button--secondary" disabled={action.working || !item.published && !item.zonities?.length} onClick={() => save({ ...item, published: !item.published })}>{item.published ? "Pause" : "Publish"}</button>
            </div>
          </li>)}</ul>
        </li>;
      })}</ul>
    </>}
    {action.message && <p role="status">{action.message}</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </section>;
}

function MenuEditor({ item, product, priceOnly, provider, slug, disabled, onSave, onClose }: {
  item?: MenuItem; product?: MenuItem; priceOnly?: boolean; provider: string; slug: string; disabled: boolean;
  onSave: (input: MenuItem) => void; onClose: () => void;
}) {
  const [currency, setCurrency] = useState(item?.currency ?? product?.currency ?? "INR");
  const [price, setPrice] = useState(item ? String(item.price_minor / 10 ** minorDigits(item.currency)) : "");
  const [error, setError] = useState("");
  const [zones, setZones] = useState(item?.zonities ?? product?.zonities ?? []);
  const existingProduct = item?.product_id || product?.product_id || "";
  const canRename = !existingProduct || Boolean(item && item.id === item.product_id);
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const fields = new FormData(event.currentTarget);
    const digits = minorDigits(currency);
    const parts = /^(\d+)(?:[.,](\d+))?$/.exec(price.trim());
    if (!parts || (parts[2]?.length ?? 0) > digits) { setError("Enter a price in the selected currency."); return; }
    const amount = Number(parts[1]) * 10 ** digits + Number((parts[2] ?? "").padEnd(digits, "0"));
    if (!Number.isSafeInteger(amount) || amount > 1_000_000_000) { setError("Enter a smaller price."); return; }
    onSave({
      provider_id: provider, offering_slug: slug, product_id: existingProduct, id: item?.id ?? "", version: item?.version ?? 0,
      name: canRename && !priceOnly ? String(fields.get("name")) : item?.name ?? product?.name ?? "",
      description: canRename && !priceOnly ? String(fields.get("description")) : item?.description ?? product?.description ?? "",
      variant: priceOnly ? item?.variant ?? "" : String(fields.get("variant")),
      price_minor: amount, currency, published: item?.published ?? false, zonities: zones
    });
  }
  return <form className="offering-menu-product offering-menu-stack" onSubmit={submit}>
    <h2>{priceOnly ? `Price · ${item?.name}` : item ? "Edit item" : product ? `Add variant · ${product.name}` : "Add item"}</h2>
    <fieldset className="offering-menu-stack offering-menu-fields" disabled={disabled}>
      {!priceOnly && <>
        {canRename && <>
          <label className="workspace-field">Name<input autoFocus className="workspace-input" name="name" defaultValue={item?.name} required maxLength={120} /></label>
          <label className="workspace-field">Description<textarea className="workspace-input" name="description" defaultValue={item?.description} required maxLength={2000} /></label>
        </>}
        <label className="workspace-field">Variant name<input className="workspace-input" name="variant" defaultValue={item?.variant} required={!!product} maxLength={40} /></label>
      </>}
      <div className="offering-menu-price-fields">
        <label className="workspace-field">Price<input autoFocus={priceOnly} className="workspace-input" inputMode="decimal" value={price} onChange={event => setPrice(event.target.value)} required /></label>
        <label className="workspace-field">Currency<input className="workspace-input" value={currency} onChange={event => setCurrency(event.target.value.toUpperCase())} required pattern="[A-Z]{3}" maxLength={3} /></label>
      </div>
      {!priceOnly && <ZonityPicker provider={provider} selected={zones} onChange={setZones} />}
      <div className="offering-menu-quantity"><button type="submit" className="button button--primary">{priceOnly ? "Save price" : "Save item"}</button><button type="button" className="button button--secondary" onClick={onClose}>Cancel</button></div>
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>;
}


function ZonityPicker({ provider, selected, onChange }: { provider: string; selected: string[]; onChange: (zones: string[]) => void }) {
  const [query, setQuery] = useState("");
  const [search, setSearch] = useState("");
  const [more, setMore] = useState<Zonity[]>([]);
  const [known, setKnown] = useState<Map<string, string>>(new Map());
  const searchRevision = useRef(0);
  const [loadSearch, setLoadSearch] = useState<string>();
  const action = useAction();
  const resource = useResource(signal => commerceAPI.zonities(provider, search, 0, signal), { key: ["provider", "menu-zonities", provider, search] });
  const pages = [...resource.data?.zonities ?? [], ...more];
  const options = [...new Map(pages.map(zone => [zone.id, zone])).values()];
  const names = new Map([...known, ...options.map(zone => [zone.id, zone.name] as const)]);
  function applySearch() {
    const term = query.trim();
    if (term === search) return;
    searchRevision.current++;
    setKnown(names);
    setMore([]);
    setSearch(term);
  }
  function loadMore() {
    const revision = searchRevision.current;
    setLoadSearch(search);
    void action.run(async () => {
      try { return await commerceAPI.zonities(provider, search, pages.length); }
      catch (error) {
        if (revision === searchRevision.current) throw error;
        return undefined;
      }
    }, next => {
      if (next && revision === searchRevision.current) setMore(previous => [...previous, ...next.zonities]);
    }, "", undefined, search);
  }
  return <div className="offering-menu-stack">
    <div className="offering-menu-row">
      <label className="workspace-field">Zonities served<input type="search" className="workspace-input" value={query} maxLength={120} onChange={event => setQuery(event.target.value)} onKeyDown={event => { if (event.key === "Enter") { event.preventDefault(); applySearch(); } }} /></label>
      <button type="button" className="button button--secondary" onClick={applySearch}>Search zonities</button>
    </div>
    {selected.length > 0 && <ul className="offering-menu-list">{selected.map(id => <li key={id} className="offering-menu-row">
      <span>{names.get(id) ?? "Selected zonity"}</span><button type="button" className="button button--secondary" onClick={() => onChange(selected.filter(zone => zone !== id))}>Remove</button>
    </li>)}</ul>}
    <ResourceState {...resource} label="zonities" />
    {options.filter(zone => !selected.includes(zone.id)).map(zone => <button key={zone.id} type="button" className="button button--secondary" disabled={selected.length >= 100} onClick={() => { setKnown(names); onChange([...selected, zone.id]); }}>Add {zone.name}</button>)}
    {resource.data && pages.length < resource.data.total && <button type="button" className="button button--secondary" disabled={action.workingFor(search)} onClick={loadMore}>More zonities</button>}
    {resource.data?.total === 0 && <p>No zonities found.</p>}
    {loadSearch === search && action.error && <p role="alert">{action.error}</p>}
  </div>;
}
