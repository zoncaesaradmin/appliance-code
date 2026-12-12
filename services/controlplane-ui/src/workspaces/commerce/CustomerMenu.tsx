import { useEffect, useRef, useState } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { useAction, useResource } from "../../platform/useResource";
import { ApiError } from "../../platform/api/transport";
import { randomUUID } from "../../lib/randomUUID";
import { customerResources } from "../customer/resources";
import { useCustomerOfferingContext } from "../customer/OfferingContext";
import { commerceAPI, money, type Menu, type MenuPage } from "./api";
import { useCustomerCart } from "./useCustomerCart";
import "./commerce.css";

async function menuDirectory(zone: string, slug: string, signal: AbortSignal): Promise<MenuPage | null> {
  try { return await commerceAPI.menus(zone, slug, "", signal); }
  catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

export function CustomerMenus({ zone, account }: { zone: string; account?: string }) {
  const resource = useResource(signal => menuDirectory(zone, "", signal), { key: ["customer", "menus", account ?? "", zone], staleTime: 0 });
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
    </ul> : resource.data === null && !error ? <p>Offerings are unavailable right now.</p>
      : resource.data && !error && <p>No offerings are available in this zonity right now.</p>}
    {cursor && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => void action.run(() => commerceAPI.menus(zone, "", cursor), page => { setExtra(current => [...current, ...page.menus]); setAfter(page.next_cursor ?? null); }, "")}>More offerings</button>}
    {action.error && <p role="alert">{action.error}</p>}
  </div>;
}

export function CustomerMenu({ pathname }: { pathname: string }) {
  const slug = pathname.slice("/app/offerings/".length);
  const membership = useCustomerOfferingContext();
  const zone = membership.zone_id;
  const scope = membership.operator_account_id ?? "";
  const directory = useResource(signal => menuDirectory(zone, slug, signal), { key: ["customer", "menu", scope, zone, slug], staleTime: 0 });
  const [provider, setProvider] = useState("");
  const [extra, setExtra] = useState<Menu[]>([]);
  const [after, setAfter] = useState<string | null>();
  const [showProviders, setShowProviders] = useState(false);
  const action = useAction();
  const directoryOptions = directory.data ? [...new Map([...directory.data.menus, ...extra].map(menu => [menu.provider_id, menu])).values()] : [];
  const cursor = directory.data && (after === undefined ? directory.data.next_cursor : after);
  const profile = directoryOptions.find(menu => menu.provider_id === provider);
  const sole = directory.data?.menus.length === 1 && !directory.data.next_cursor ? directory.data.menus[0] : undefined;
  const selected = sole ?? profile;
  return <div className="offering-menu-stack">
    <header><h1>{directoryOptions[0]?.name ?? "Offering menu"}{selected?.provider_name && <> <span className="customer-menu-provider">(by {selected.provider_name})</span></>}</h1></header>
    <ResourceState {...directory} label="offering menu" />
    {directory.data === null && !directory.error && <p>Offerings are unavailable right now.</p>}
    {directory.data && !directory.error && !directoryOptions.length && <p>No providers have an offering menu in this zonity yet.</p>}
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
    {!directory.error && directory.data && (sole
      ? <MenuItems key={sole.provider_id} scope={scope} zone={zone} menu={sole} page={directory.data} />
      : profile && <SelectedProviderMenu key={profile.provider_id} scope={scope} zone={zone} menu={profile} />)}
  </div>;
}

function useCart(zone: string, scope: string) {
  const resource = useCustomerCart(zone, scope);
  const action = useAction();
  const update = (item: string, quantity: number) => {
    const cart = resource.data;
    if (cart && !resource.refreshing) void action.run(() => commerceAPI.quantity(zone, item, quantity, cart.version), resource.reconcile, "", resource.retry);
  };
  return { resource, action, update };
}

type MenuScope = { menu: Menu; zone: string; scope: string };

function SelectedProviderMenu({ menu, zone, scope }: MenuScope) {
  const resource = useResource(signal => commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, "", signal), { key: ["customer", "menu-items", scope, zone, menu.offering_slug, menu.provider_id] });
  return <>
    <ResourceState {...resource} label="menu items" />
    {resource.data && !resource.error && <MenuItems menu={menu} zone={zone} scope={scope} page={resource.data} />}
  </>;
}

function MenuItems({ menu, zone, scope, page }: MenuScope & { page: MenuPage }) {
  const [more, setMore] = useState<{ first: MenuPage; items: MenuPage["items"]; next?: string }>();
  const moreAction = useAction();
  const { resource, action, update } = useCart(zone, scope);
  const continuation = more?.first === page ? more : undefined;
  const cursor = continuation ? continuation.next : page.next_item;
  const products = new Map<string, MenuPage["items"]>();
  for (const item of [...page.items, ...continuation?.items ?? []]) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  const quantities = new Map(resource.data?.lines.map(line => [line.id, line.quantity]));
  const canEdit = !!resource.data && !resource.error && !resource.refreshing && !action.working;
  return <div className="offering-menu-stack">
    {resource.error && <ResourceState {...resource} label="cart" />}
    {!products.size && <p>This provider has no items available here.</p>}
    <ul className="offering-menu-list">{[...products].map(([id, variants]) => <CustomerMenuProduct key={id} variants={variants} quantities={quantities} canEdit={canEdit} update={update} />)}</ul>
    {cursor && <button type="button" className="button button--secondary" disabled={moreAction.working} onClick={() => void moreAction.run(() => commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, cursor), next => {
      setMore({ first: page, items: [...continuation?.items ?? [], ...next.items], next: next.next_item });
    }, "")}>More items</button>}
    {(action.error || moreAction.error) && <p role="alert">{action.error || moreAction.error}</p>}
  </div>;
}

function CustomerMenuProduct({ variants, quantities, canEdit, update }: {
  variants: MenuPage["items"]; quantities: Map<string, number>; canEdit: boolean; update: (item: string, quantity: number) => void;
}) {
  const [expanded, setExpanded] = useState(true);
  return <li className="offering-menu-product customer-menu-product">
    <h2><button type="button" className="customer-menu-product__toggle" aria-expanded={expanded} onClick={() => setExpanded(open => !open)}>
      {variants[0].name}<span aria-hidden="true" className="customer-menu-product__chevron" />
    </button></h2>
    <div hidden={!expanded} className="customer-menu-product__details">
      {variants[0].description && <p>{variants[0].description}</p>}
      <ul className="offering-menu-list">{variants.map(item => <li key={item.id} className="offering-menu-row">
        <span>{item.variant && <strong>{item.variant} · </strong>}{money(item.price_minor, item.currency)}</span>
        <Quantity label={`${item.name} ${item.variant}`.trim()} value={quantities.get(item.id) ?? 0} disabled={!canEdit} onChange={value => update(item.id, value)} />
      </li>)}</ul>
    </div>
  </li>;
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
  const [reviewed, setReviewed] = useState<{ groupKey: string; quote: string }>();
  const [detailsByGroup, setDetailsByGroup] = useState<Record<string, string>>({});
  const [priceChanged, setPriceChanged] = useState(false);
  const previousPrices = useRef(new Map<string, string>());
  const status = useRef<HTMLParagraphElement>(null);
  const problem = useRef<HTMLParagraphElement>(null);
  const reviewHeading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { if (checkout.message) status.current?.focus(); }, [checkout.message]);
  useEffect(() => { if (priceChanged && checkout.error) problem.current?.focus(); }, [checkout.error, priceChanged]);
  useEffect(() => { if (reviewed) reviewHeading.current?.focus(); }, [reviewed]);
  const busy = action.working || checkout.working || resource.refreshing || !!resource.error;
  return <div className="offering-menu-stack customer-checkout">
    <WorkspacePageHeading title="Cart" scope={{ label: "Your locality", name: membership.name }}>
      <ResourceLink className="workspace-inline-link" href="/app/offerings">Continue browsing</ResourceLink>
    </WorkspacePageHeading>
    <ResourceState {...resource} label="cart" />
    <ActionFeedback working={action.working} error={action.error} message="" />
    {checkout.working && !checkout.message && <p role="status">Placing order…</p>}
    {checkout.error && <p className="workspace-feedback workspace-feedback--error" ref={problem} tabIndex={-1} role="alert">
      {priceChanged ? "Your cart, prices, or availability changed. Review the updated order before placing it." : checkout.error}
    </p>}
    {checkout.message && <p className="workspace-feedback customer-checkout__confirmation" ref={status} tabIndex={-1} role="status">
      {checkout.message} <ResourceLink className="workspace-inline-link" href="/app/activity">View activity</ResourceLink>
    </p>}
    {resource.data === null && <p>Ordering is unavailable on this appliance.</p>}
    {resource.data?.lines.length === 0 && !resource.error && !checkout.message && <p>Your cart is empty.</p>}
    {resource.data?.groups.map(group => {
      const groupKey = `${group.provider_id}:${group.currency}`;
      const reviewing = reviewed?.groupKey === groupKey && reviewed.quote === group.quote;
      const details = detailsByGroup[groupKey] ?? "";
      const lines = resource.data?.lines.filter(line => line.provider_id === group.provider_id && line.currency === group.currency) ?? [];
      return <section className="offering-menu-product offering-menu-stack" key={groupKey}>
        <h2>{group.provider_name || "Provider order"}</h2>
        <ul className="offering-menu-list">{lines.map(line => <li className="offering-menu-row" key={line.id}>
          <div><strong>{line.name}{line.variant && ` · ${line.variant}`}</strong><div>{line.available
            ? `${money(line.price_minor, line.currency)}${line.quantity > 1 ? " each" : ""}`
            : "Unavailable"}{priceChanged && previousPrices.current.has(line.id) && previousPrices.current.get(line.id) !== `${line.currency}:${line.price_minor}` && <span> · Price updated</span>}</div></div>
          <Quantity label={line.name} value={line.quantity} disabled={busy || !line.available} onChange={qty => { setReviewed(undefined); update(line.id, qty); }} />
          {!line.available && <button type="button" className="button button--secondary" disabled={busy} onClick={() => update(line.id, 0)}>Remove</button>}
        </li>)}</ul>
        {reviewing && <div className="customer-checkout__review">
          <h3 ref={reviewHeading} tabIndex={-1}>Review your order</h3>
          <label className="workspace-field">Additional instructions (optional)
            <textarea className="workspace-input" value={details} maxLength={300} disabled={checkout.working} onChange={event => { const value = event.target.value; setDetailsByGroup(current => ({ ...current, [groupKey]: value })); }} />
          </label>
        </div>}
        <div className="offering-menu-row customer-checkout__total"><div><span className="workspace-muted">Order total</span><br /><strong>{money(group.total_minor, group.currency)}</strong></div>
          {!reviewing ? <button type="button" className="button button--primary" disabled={!group.available || busy} onClick={() => {
            checkout.clearFeedback();
            setReviewed({ groupKey, quote: group.quote });
            setPriceChanged(false);
          }}>Review order</button>
            : <button type="button" className="button button--primary" disabled={!group.available || busy} onClick={() => {
              const intent = JSON.stringify([group.quote, details.trim()]);
              const key = keys.current.get(intent) ?? randomUUID(); keys.current.set(intent, key);
              previousPrices.current = new Map(lines.map(line => [line.id, `${line.currency}:${line.price_minor}`]));
              void checkout.run(async () => {
                try { return await commerceAPI.checkout(zone, group, key, details.trim()); }
                catch (error) { if (error instanceof ApiError && error.status === 409) { setReviewed(undefined); setPriceChanged(true); } throw error; }
              }, async () => {
                setReviewed(undefined);
                await resource.invalidate([customerResources.orders], false, false);
                return await resource.reconcile();
              }, "Order placed.", async () => {
                await resource.invalidate([customerResources.orders], false, false);
                return await resource.retry();
              });
            }}>Place order</button>}
        </div>
      </section>;
    })}
  </div>;
}
