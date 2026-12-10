import { useState, type FormEvent } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, money, type MenuItem } from "./api";
import { ProviderMenuZonities } from "./ProviderMenuZonities";
import type { ProviderZonitySearch } from "../provider/api/types";
import "./commerce.css";

function minorDigits(currency: string) {
  if (!/^[A-Z]{3}$/.test(currency)) return 2;
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

type ProviderMenuScope = { provider: string; slug: string; zonities?: boolean; search?: ProviderZonitySearch };

export function ProviderMenu(props: ProviderMenuScope) {
  const base = `/provider/dashboard/${props.slug}`;
  return <section className="mobile-workspace__page offering-menu-stack">
    <header>
      <h1>{props.zonities ? "Zonities" : "Offering menu"}</h1>
      <nav className="offering-management-tabs" aria-label="Offering management">
        <ResourceLink href={`${base}/menu`} aria-current={!props.zonities ? "page" : undefined}>Menu</ResourceLink>
        <ResourceLink href={`${base}/zonities`} aria-current={props.zonities ? "page" : undefined}>Zonities</ResourceLink>
      </nav>
    </header>
    <ProviderMenuContent {...props} />
  </section>;
}

export function ProviderMenuContent({ provider, slug, zonities, search, offeringName }: ProviderMenuScope & { offeringName?: string }) {
  const resource = useResource(signal => commerceAPI.providerMenu(provider, slug, signal), { key: ["provider", "menu", provider, slug] });
  const [editor, setEditor] = useState<{ item?: MenuItem; product?: MenuItem; priceOnly?: boolean }>();
  const action = useAction();
  const ItemHeading = offeringName ? "h3" : "h2";
  const products = new Map<string, MenuItem[]>();
  for (const item of resource.data ?? []) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  function save(input: MenuItem) {
    void action.run(() => commerceAPI.saveItem(input), saved => {
      if (resource.data) resource.setData([...resource.data.filter(item => item.id !== saved.id), saved].map(item => item.product_id === saved.product_id ? { ...item, name: saved.name, description: saved.description } : item));
      setEditor(undefined);
    }, zonities ? "Zonities saved." : "Menu saved.", resource.retry);
  }
  return <div className="offering-menu-stack">
    {(offeringName || (!zonities && resource.data)) && <div className="offering-menu-row">
      {offeringName && <h2>{offeringName}</h2>}
      {!zonities && resource.data && <button type="button" className="button button--primary"
        aria-label={offeringName ? `Add item to ${offeringName}` : undefined}
        onClick={() => setEditor({})} disabled={action.working}>Add item</button>}
    </div>}
    <ResourceState {...resource} label="offering menu" />
    {resource.data && (zonities ? <ProviderMenuZonities provider={provider} items={resource.data} saving={action.working} onSave={save} search={search} /> : <>
      {!products.size && <p>Your menu is empty.</p>}
      {editor && <MenuEditor key={`${editor.item?.id ?? editor.product?.id ?? "new"}:${editor.priceOnly ? "price" : "full"}`} {...editor} provider={provider} slug={slug} heading={ItemHeading} disabled={action.working} onSave={save} onClose={() => setEditor(undefined)} />}
      <ul className="offering-menu-list">{[...products].map(([id, items]) => {
        const product = items.find(item => item.id === id) ?? items[0];
        return <li key={id} className="offering-menu-product">
          <div className="offering-menu-row"><div><ItemHeading>{product.name}</ItemHeading><p>{product.description}</p></div>
            <button type="button" className="button button--secondary" disabled={action.working} onClick={() => setEditor({ product })}>Add variant</button>
          </div>
          <ul className="offering-menu-list">{items.map(item => <li className="offering-menu-row" key={item.id}>
            <div><strong>{item.variant || "Standard"}</strong><div>{item.published ? "Published" : hasCoverage(item) ? "Paused" : "Set zonities to publish"}</div></div>
            <div className="offering-menu-quantity">
              <button type="button" className="button button--secondary" aria-label={`Edit price for ${item.name} ${item.variant}`.trim()} disabled={action.working} onClick={() => setEditor({ item, priceOnly: true })}>{money(item.price_minor, item.currency)}</button>
              <button type="button" className="button button--secondary" aria-label={`Edit ${item.name} ${item.variant}`.trim()} disabled={action.working} onClick={() => setEditor({ item })}>Edit</button>
              <button type="button" className="button button--secondary" disabled={action.working || !item.published && !hasCoverage(item)} onClick={() => save({ ...item, published: !item.published })}>{item.published ? "Pause" : "Publish"}</button>
            </div>
          </li>)}</ul>
        </li>;
      })}</ul>
    </>)}
    {action.message && <p role="status">{action.message}</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </div>;
}

function hasCoverage(item: MenuItem) {
  return item.has_coverage ?? Boolean(item.zonities?.length);
}

function MenuEditor({ item, product, priceOnly, provider, slug, heading: Heading, disabled, onSave, onClose }: {
  item?: MenuItem; product?: MenuItem; priceOnly?: boolean; provider: string; slug: string; heading: "h2" | "h3"; disabled: boolean;
  onSave: (input: MenuItem) => void; onClose: () => void;
}) {
  const [currency, setCurrency] = useState(item?.currency ?? product?.currency ?? "INR");
  const [price, setPrice] = useState(item ? String(item.price_minor / 10 ** minorDigits(item.currency)) : "");
  const [error, setError] = useState("");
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
      price_minor: amount, currency, published: item?.published ?? false, zonities: item?.zonities ?? []
    });
  }
  return <form className="offering-menu-product offering-menu-stack" onSubmit={submit}>
    <Heading>{priceOnly ? `Price · ${item?.name}` : item ? "Edit item" : product ? `Add variant · ${product.name}` : "Add item"}</Heading>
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
      <div className="offering-menu-quantity"><button type="submit" className="button button--primary">{priceOnly ? "Save price" : "Save item"}</button><button type="button" className="button button--secondary" onClick={onClose}>Cancel</button></div>
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>;
}
