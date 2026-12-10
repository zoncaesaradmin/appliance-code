import { useEffect, useRef, useState } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { ApiError } from "../../platform/api/transport";
import { randomUUID } from "../../lib/randomUUID";
import { customerResources } from "../customer/resources";
import { useCustomerOfferingContext } from "../customer/OfferingContext";
import { commerceAPI, money, type Menu, type MenuPage } from "./api";
import "./commerce.css";

async function menuDirectory(zone: string, signal: AbortSignal): Promise<MenuPage | null> {
  try { return await commerceAPI.menus(zone, "", "", signal); }
  catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

export function CustomerMenus({ zone, account }: { zone: string; account?: string }) {
  const resource = useResource(signal => menuDirectory(zone, signal), { key: ["customer", "menus", account ?? "", zone] });
  const [extra, setExtra] = useState<Menu[]>([]);
  const [after, setAfter] = useState<string | null>();
  const action = useAction();
  const cursor = after === undefined ? resource.data?.next_cursor : after;
  const offerings = new Map([...resource.data?.menus ?? [], ...extra].map(menu => [menu.offering_slug, menu.name]));
  const error = resource.error;
  return <div className="offering-menu-stack">
    <ResourceState {...resource} error={error} label="offerings" />
    {offerings.size > 0 ? <ul className="offering-menu-list">
      {[...offerings].map(([slug, name]) => <li key={slug}><ResourceLink className="offering-menu-entry" href={`/app/offerings/${slug}`}>{name}<span aria-hidden="true">›</span></ResourceLink></li>)}
    </ul> : !resource.loading && !error && <p>There are no offering menus in this zonity yet.</p>}
    {cursor && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => void action.run(() => commerceAPI.menus(zone, "", cursor), page => { setExtra(current => [...current, ...page.menus]); setAfter(page.next_cursor ?? null); }, "")}>More offerings</button>}
    {action.error && <p role="alert">{action.error}</p>}
    {resource.data && <ResourceLink className="button button--secondary" href="/app/cart">View cart</ResourceLink>}
  </div>;
}

export function CustomerMenu({ pathname }: { pathname: string }) {
  const slug = pathname.slice("/app/offerings/".length);
  const membership = useCustomerOfferingContext();
  const zone = membership.zone_id;
  const scope = membership.operator_account_id ?? "";
  const directory = useResource(signal => commerceAPI.menus(zone, slug, "", signal), { key: ["customer", "menu", scope, zone, slug] });
  const [provider, setProvider] = useState("");
  const [extra, setExtra] = useState<Menu[]>([]);
  const [after, setAfter] = useState<string | null>();
  const [showProviders, setShowProviders] = useState(false);
  const action = useAction();
  const directoryOptions = [...new Map([...directory.data?.menus ?? [], ...extra].map(menu => [menu.provider_id, menu])).values()];
  const cursor = after === undefined ? directory.data?.next_cursor : after;
  const profile = directoryOptions.find(menu => menu.provider_id === provider);
  const sole = directory.data?.menus.length === 1 && !directory.data.next_cursor ? directory.data.menus[0] : undefined;
  const selected = profile ?? sole;
  return <div className="offering-menu-stack">
    <header><h1>{directoryOptions[0]?.name ?? "Offering menu"}</h1>{selected && <p>{selected.provider_name}</p>}</header>
    <ResourceState {...directory} label="offering menu" />
    {directory.data && !directoryOptions.length && <p>No providers have an offering menu in this zonity yet.</p>}
    {directoryOptions.length > 0 && !sole && <div className="offering-menu-stack" aria-label="Providers">
      <div className="offering-provider-switch">
        {directoryOptions.slice(0, 3).map(menu => <button type="button" key={menu.provider_id} className="button button--secondary" aria-pressed={menu.provider_id === profile?.provider_id} onClick={() => setProvider(menu.provider_id)}>{menu.provider_name}</button>)}
        {(directoryOptions.length > 3 || cursor) && <button type="button" className="button button--secondary" aria-expanded={showProviders} onClick={() => setShowProviders(current => !current)}>All providers</button>}
      </div>
      {showProviders && <div className="offering-menu-stack">
        <label className="workspace-field">Provider
          <select className="workspace-input" value={provider} onChange={event => setProvider(event.target.value)}>
            <option value="">Choose a provider</option>
            {directoryOptions.map(menu => <option key={menu.provider_id} value={menu.provider_id}>{menu.provider_name}</option>)}
          </select>
        </label>
        {cursor && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => void action.run(() => commerceAPI.menus(zone, slug, cursor), page => { setExtra(current => [...current, ...page.menus]); setAfter(page.next_cursor ?? null); }, "")}>More providers</button>}
        {action.error && <p role="alert">{action.error}</p>}
      </div>}
    </div>}
    {selected && <MenuItems key={selected.provider_id} scope={scope} zone={zone} menu={selected} initial={sole ? directory.data : undefined} />}
  </div>;
}

function useCart(zone: string, scope: string) {
  const resource = useResource(signal => commerceAPI.cart(zone, signal), { key: ["customer", "cart", scope, zone], staleTime: 0 });
  const action = useAction();
  const update = (item: string, quantity: number) => {
    if (resource.data && !resource.refreshing) void action.run(() => commerceAPI.quantity(zone, item, quantity, resource.data!.version), resource.retry, "", resource.retry);
  };
  return { resource, action, update };
}

function MenuItems({ menu, initial, zone, scope }: { menu: Menu; initial?: MenuPage; zone: string; scope: string }) {
  const page = useResource(signal => initial ? Promise.resolve(initial) : commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, "", signal), { key: ["customer", "menu-items", scope, zone, menu.offering_slug, menu.provider_id] });
  const [more, setMore] = useState<MenuPage>();
  const moreAction = useAction();
  const { resource, action, update } = useCart(zone, scope);
  const cursor = more ? more.next_item : page.data?.next_item;
  const products = new Map<string, MenuPage["items"]>();
  for (const item of [...(page.data?.items ?? []), ...(more?.items ?? [])]) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  const quantities = new Map(resource.data?.lines.map(line => [line.id, line.quantity]));
  const canEdit = !!resource.data && !resource.error && !resource.refreshing && !action.working;
  const count = resource.data?.lines.reduce((sum, line) => sum + line.quantity, 0) ?? 0;
  return <div className="offering-menu-stack">
    <ResourceState {...page} label="menu items" />
    {resource.error && <ResourceState {...resource} label="cart" />}
    {page.data && !products.size && <p>This provider has no items available here.</p>}
    <ul className="offering-menu-list">{[...products].map(([id, variants]) => <li key={id} className="offering-menu-product">
      <h2>{variants[0].name}</h2><p>{variants[0].description}</p>
      <ul className="offering-menu-list">{variants.map(item => <li key={item.id} className="offering-menu-row">
        <span>{item.variant && <strong>{item.variant} · </strong>}{money(item.price_minor, item.currency)}</span>
        <Quantity label={`${item.name} ${item.variant}`.trim()} value={quantities.get(item.id) ?? 0} disabled={!canEdit} onChange={value => update(item.id, value)} />
      </li>)}</ul>
    </li>)}</ul>
    {cursor && <button type="button" className="button button--secondary" disabled={moreAction.working} onClick={() => void moreAction.run(() => commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, cursor), next => setMore(previous => ({ ...next, items: [...previous?.items ?? [], ...next.items] })), "")}>More items</button>}
    {(action.error || moreAction.error) && <p role="alert">{action.error || moreAction.error}</p>}
    {count > 0 && <div className="offering-menu-basket"><ResourceLink className="button button--primary" href="/app/cart">View cart · {count} {count === 1 ? "item" : "items"}</ResourceLink></div>}
  </div>;
}

function Quantity({ label, value, disabled, onChange }: { label: string; value: number; disabled: boolean; onChange: (value: number) => void }) {
  if (value === 0) return <button className="button button--secondary" type="button" disabled={disabled} aria-label={`Add ${label}`} onClick={() => onChange(1)}>Add</button>;
  return <div className="offering-menu-quantity" role="group" aria-label={`Quantity for ${label}`}>
    <button className="button button--secondary" type="button" disabled={disabled} aria-label={`Remove one ${label}`} onClick={() => onChange(value - 1)}>−</button>
    <output aria-live="polite">{value}</output>
    <button className="button button--secondary" type="button" disabled={disabled || value >= 1000} aria-label={`Add one ${label}`} onClick={() => onChange(value + 1)}>+</button>
  </div>;
}

export function CustomerCart() {
  const membership = useCustomerOfferingContext();
  const zone = membership.zone_id;
  const { resource, action, update } = useCart(zone, membership.operator_account_id ?? "");
  const checkout = useAction();
  const keys = useRef(new Map<string, string>());
  const [reviewed, setReviewed] = useState("");
  const [detailsByGroup, setDetailsByGroup] = useState<Record<string, string>>({});
  const [priceChanged, setPriceChanged] = useState(false);
  const previousPrices = useRef(new Map<string, string>());
  const status = useRef<HTMLParagraphElement>(null);
  useEffect(() => { if (checkout.message) status.current?.focus(); }, [checkout.message]);
  return <div className="offering-menu-stack">
    <h1>Cart</h1><p>{membership.name}</p>
    <ResourceState {...resource} label="cart" />
    {resource.data?.lines.length === 0 && <p>Your cart is empty.</p>}
    {resource.data?.groups.map(group => {
      const groupKey = `${group.provider_id}:${group.currency}`;
      const details = detailsByGroup[groupKey] ?? "";
      const lines = resource.data?.lines.filter(line => line.provider_id === group.provider_id && line.currency === group.currency) ?? [];
      return <section className="offering-menu-product offering-menu-stack" key={groupKey}>
        <h2>{group.provider_name || "Provider order"}</h2>
        <ul className="offering-menu-list">{lines.map(line => <li className="offering-menu-row" key={line.id}>
          <div><strong>{line.name}{line.variant && ` · ${line.variant}`}</strong><div>{line.available ? money(line.price_minor, line.currency) : "Unavailable"}{priceChanged && previousPrices.current.has(line.id) && previousPrices.current.get(line.id) !== `${line.currency}:${line.price_minor}` && <span> · Price updated</span>}</div></div>
          <Quantity label={line.name} value={line.quantity} disabled={action.working || checkout.working || !!resource.error || !line.available} onChange={qty => { setReviewed(""); update(line.id, qty); }} />
          {!line.available && <button type="button" className="button button--secondary" disabled={action.working || checkout.working} onClick={() => update(line.id, 0)}>Remove</button>}
        </li>)}</ul>
        {reviewed === group.quote && <label className="workspace-field">Delivery or pickup details
          <textarea className="workspace-input" value={details} maxLength={300} onChange={event => { const value = event.target.value; setDetailsByGroup(current => ({ ...current, [groupKey]: value })); }} required />
        </label>}
        <div className="offering-menu-row"><strong>{money(group.total_minor, group.currency)}</strong>
          {reviewed !== group.quote ? <button type="button" className="button button--secondary" disabled={!group.available || action.working || checkout.working || !!resource.error} onClick={() => { setReviewed(group.quote); setPriceChanged(false); }}>Review order</button>
            : <button type="button" className="button button--primary" disabled={!group.available || !details.trim() || action.working || checkout.working || !!resource.error} onClick={() => {
              const intent = JSON.stringify([group.quote, details.trim()]);
              const key = keys.current.get(intent) ?? randomUUID(); keys.current.set(intent, key);
              previousPrices.current = new Map(lines.map(line => [line.id, `${line.currency}:${line.price_minor}`]));
              void checkout.run(async () => {
                try { return await commerceAPI.checkout(zone, group, key, details.trim()); }
                catch (error) { if (error instanceof ApiError && error.status === 409) { setReviewed(""); setPriceChanged(true); } throw error; }
              }, async () => {
                setReviewed("");
                await resource.invalidate([customerResources.orders], false, false);
                return await resource.retry();
              }, "Order placed.", async () => {
                await resource.invalidate([customerResources.orders], false, false);
                return await resource.retry();
              });
            }}>Place order</button>}
        </div>
      </section>;
    })}
    {(action.error || checkout.error) && <p role="alert">{priceChanged ? "Your cart, prices, or availability changed. Review the updated order before placing it." : action.error || checkout.error}</p>}
    {checkout.message && <p ref={status} tabIndex={-1} role="status">{checkout.message} <ResourceLink href="/app/activity">View activity</ResourceLink></p>}
  </div>;
}
