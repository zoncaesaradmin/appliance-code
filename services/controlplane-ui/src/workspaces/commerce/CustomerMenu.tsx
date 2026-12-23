import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../../platform/ResourceLink";
import { installedMiniApp } from "../../offerings/MiniAppLinks";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { WorkspaceBack } from "../../platform/components/WorkspaceBack";
import { useAction, useResource } from "../../platform/useResource";
import { ApiError } from "../../platform/api/transport";
import { randomUUID } from "../../lib/randomUUID";
import { clearWaterCanCheckout, waterCanCheckout } from "../../lib/waterCanCheckout";
import { customerResources } from "../customer/resources";
import { useCustomerOfferingContext } from "../customer/OfferingContext";
import { customerOfferingBack } from "../customer/routes";
import { commerceAPI, money, type Cart, type Menu, type MenuItem, type MenuPage, type WaterAvailability } from "./api";
import { deliveryDateTime, deliveryOrderBy } from "./waterDeliveryTime";
import { useCustomerCart } from "./useCustomerCart";
import "./commerce.css";
import "./water-delivery.css";

function PriceAdjustment({ item }: { item: MenuItem }) {
  const adjustment = item.customer_adjustment_minor;
  if (!adjustment || item.base_price_minor === undefined) return null;
  return <small className="workspace-muted"> · {money(item.base_price_minor, item.currency)} base {adjustment > 0 ? "+" : "−"} {money(Math.abs(adjustment), item.currency)} per can</small>;
}

function WaterDelivery({ delivery, upcoming = false }: { delivery?: WaterAvailability; upcoming?: boolean }) {
  if (!delivery) return null;
  const [next, ...later] = delivery.windows;
  if (!next) return <p className="workspace-muted">No delivery window is available yet.</p>;
  return <div className="water-customer-window">
    <p><strong>Next delivery</strong> · {deliveryDateTime(next)}</p>
    <p className="workspace-muted">Order by {deliveryOrderBy(next)}</p>
    {upcoming && later.length > 0 && <ul aria-label="Following deliveries">{later.map(window =>
      <li key={window.start}>{deliveryDateTime(window)}</li>)}</ul>}
  </div>;
}

async function menuDirectory(zone: string, slug: string, signal: AbortSignal): Promise<MenuPage | null> {
  try { return await commerceAPI.menus(zone, slug, "", signal); }
  catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

function customerAppLink(path: string, zone: string) {
  return `${path}?${new URLSearchParams({ zone_id: zone })}`;
}

export function MiniAppOfferingEntry({ pathname }: { pathname: string }) {
  const membership = useCustomerOfferingContext();
  const app = installedMiniApp("customer", pathname.slice("/app/offerings/".length));
  if (!app) return null;
  return <section className="workspace-resource workspace-section">
    <WorkspacePageHeading title={app.title} scope={{ label: "Your locality", name: membership.name }}
      back={<WorkspaceBack spa {...customerOfferingBack()} />} />
    <a className="button button--primary" href={customerAppLink(app.path, membership.zone_id)}>Open {app.title}</a>
  </section>;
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
    <ResourceState {...resource} label="products and services"
      empty={resource.data && !offerings.size && !cursor ? "No products or services are available here right now." : undefined} />
    {offerings.size > 0 ? <ul className="offering-menu-list">
      {[...offerings].map(([slug, name]) => {
        const app = installedMiniApp("customer", slug);
        const label = <>{name}<span aria-hidden="true">›</span></>;
        return <li key={slug}>{app
          ? <a className="offering-menu-entry" href={customerAppLink(app.path, zone)}>{label}</a>
          : <ResourceLink className="offering-menu-entry" href={`/app/offerings/${slug}`}>{label}</ResourceLink>}</li>;
      })}
    </ul> : resource.data === null && !error && !resource.refreshing && <p>Products and services are unavailable right now.</p>}
    {cursor && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => void action.run(() => commerceAPI.menus(zone, "", cursor), page => { setExtra(current => [...current, ...page.menus]); setAfter(page.next_cursor ?? null); }, "")}>Show more</button>}
    <ActionFeedback {...action} workingLabel="Loading more…" />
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
  return <div className="workspace-page">
    <WorkspacePageHeading title={<>{directoryOptions[0]?.name ?? "Menu"}{selected?.provider_name && <> <span className="customer-menu-provider">(by {selected.provider_name})</span></>}</>}
      scope={{ label: "Your locality", name: membership.name }} back={<WorkspaceBack spa {...customerOfferingBack()} />} />
    <ResourceState {...directory} label="menu"
      empty={directory.data && !directoryOptions.length && !cursor ? "No providers have a menu in this Zonity yet." : undefined} />
    {directory.data === null && !directory.error && <p>Products and services are unavailable right now.</p>}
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
        <ActionFeedback {...action} workingLabel="Loading more providers…" />
      </div>}
    </div>}
    {selected && <WaterDelivery delivery={selected.water_delivery} upcoming />}
    {!directory.error && directory.data && (sole
      ? <MenuItems key={sole.provider_id} scope={scope} zone={zone} menu={sole} page={directory.data} />
      : profile && <SelectedProviderMenu key={profile.provider_id} scope={scope} zone={zone} menu={profile} />)}
  </div>;
}

function useCart(zone: string, scope: string) {
  const resource = useCustomerCart(zone, scope);
  const action = useAction();
  const update = (item: MenuItem, quantity: number, providerName?: string) => {
    const cart = resource.data;
    if (!cart || resource.refreshing || resource.error) return;
    void action.run(() => commerceAPI.quantity(zone, item.id, quantity, cart.version), async () => {
      resource.update(current => current?.version === cart.version ? confirmedCartQuantity(current, item, quantity, providerName) : current);
      return resource.reconcile();
    }, "Cart quantity updated.", resource.retry);
  };
  return { resource, action, update };
}

function confirmedCartQuantity(cart: Cart, item: MenuItem, quantity: number, providerName?: string): Cart {
  const exists = cart.lines.some(line => line.id === item.id);
  const lines = exists ? cart.lines.map(line => line.id === item.id ? { ...line, quantity } : line).filter(line => line.quantity > 0)
    : quantity ? [...cart.lines, { ...item, quantity, available: true }] : cart.lines;
  const sameGroup = (row: { provider_id: string; currency: string }) => row.provider_id === item.provider_id && row.currency === item.currency;
  const groups = cart.groups.filter(group => !sameGroup(group) || lines.some(sameGroup))
    .map(group => sameGroup(group) ? { ...group, quote: "", available: false } : group);
  if (quantity && !groups.some(sameGroup)) {
    groups.push({ provider_id: item.provider_id, provider_name: providerName, currency: item.currency, total_minor: 0, quote: "", available: false });
  }
  return { ...cart, lines, groups };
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
    <ResourceState {...resource} label="cart" quiet />
    {!products.size && !cursor && <FeedbackMessage tone="empty">This provider has no items available here.</FeedbackMessage>}
    <ul className="offering-menu-list">{[...products].map(([id, variants]) => <CustomerMenuProduct key={id} variants={variants} quantities={quantities} canEdit={canEdit}
      update={(item, value) => update(item, value, menu.provider_name)} />)}</ul>
    {cursor && <button type="button" className="button button--secondary" disabled={moreAction.working} onClick={() => void moreAction.run(() => commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, cursor), next => {
      setMore({ first: page, items: [...continuation?.items ?? [], ...next.items], next: next.next_item });
    }, "")}>More items</button>}
    <ActionFeedback {...action} resourceReportsRefresh announceSuccessOnly workingLabel="Updating cart…" />
    <ActionFeedback {...moreAction} workingLabel="Loading more items…" />
  </div>;
}

function CustomerMenuProduct({ variants, quantities, canEdit, update }: {
  variants: MenuPage["items"]; quantities: Map<string, number>; canEdit: boolean; update: (item: MenuItem, quantity: number) => void;
}) {
  const [expanded, setExpanded] = useState(true);
  return <li className="offering-menu-product customer-menu-product">
    <h2><button type="button" className="customer-menu-product__toggle" aria-expanded={expanded} onClick={() => setExpanded(open => !open)}>
      {variants[0].name}<span aria-hidden="true" className="customer-menu-product__chevron" />
    </button></h2>
    <div hidden={!expanded} className="customer-menu-product__details">
      {variants[0].description && <p>{variants[0].description}</p>}
      <ul className="offering-menu-list">{variants.map(item => <li key={item.id} className="offering-menu-row">
        <span>{item.variant && <strong>{item.variant} · </strong>}{money(item.price_minor, item.currency)}<PriceAdjustment item={item} /></span>
        <Quantity label={`${item.name} ${item.variant}`.trim()} value={quantities.get(item.id) ?? 0} disabled={!canEdit} onChange={value => update(item, value)} />
      </li>)}</ul>
    </div>
  </li>;
}

function Quantity({ label, value, disabled, onChange }: {
  label: string; value: number; disabled: boolean; onChange: (value: number, trigger: HTMLButtonElement) => void;
}) {
  const add = useRef<HTMLButtonElement>(null);
  const previous = useRef<HTMLButtonElement | null>(null);
  useLayoutEffect(() => {
    if (previous.current && !previous.current.isConnected && document.activeElement === document.body) add.current?.focus();
    if (!disabled) previous.current = null;
  }, [value, disabled]);

  function change(next: number, trigger: HTMLButtonElement) {
    if (disabled || next > 1000) return;
    if (document.activeElement === trigger) previous.current = trigger;
    onChange(next, trigger);
  }

  if (value === 0) return <button ref={add} className="button button--secondary" type="button"
    aria-disabled={disabled || undefined} aria-label={`Add ${label}`} onClick={event => change(1, event.currentTarget)}>Add</button>;
  return <div className="offering-menu-quantity" role="group" aria-label={`Quantity for ${label}`}>
    <button className="button button--secondary workspace-icon-control" type="button"
      aria-disabled={disabled || undefined} aria-label={`Remove one ${label}`} title={`Remove one ${label}`} onClick={event => change(value - 1, event.currentTarget)}>
      <Icon name="minus" />
    </button>
    <output aria-live="polite">{value}</output>
    <button ref={add} className="button button--secondary workspace-icon-control" type="button"
      aria-disabled={disabled || value >= 1000 || undefined} aria-label={`Add one ${label}`} title={`Add one ${label}`} onClick={event => change(value + 1, event.currentTarget)}>
      <Icon name="plus" />
    </button>
  </div>;
}

export function CustomerCart() {
  const membership = useCustomerOfferingContext();
  const zone = membership.zone_id;
  const account = membership.operator_account_id ?? "";
  const waterCanHref = waterCanCheckout(zone);
  const { resource, action, update } = useCart(zone, account);
  const checkout = useAction();
  const keys = useRef(new Map<string, string>());
  const [priceChanged, setPriceChanged] = useState(false);
  const previousPrices = useRef(new Map<string, string>());
  const attemptedDelivery = useRef<WaterAvailability>();
  const attemptedGroup = useRef("");
  const status = useRef<HTMLParagraphElement>(null);
  const problem = useRef<HTMLParagraphElement>(null);
  const removeTrigger = useRef<HTMLButtonElement | null>(null);
  useEffect(clearWaterCanCheckout, []);
  useEffect(() => { if (checkout.message) status.current?.focus(); }, [checkout.message]);
  useEffect(() => { if (checkout.error) problem.current?.focus(); }, [checkout.error]);
  useLayoutEffect(() => {
    const trigger = removeTrigger.current;
    if (!trigger) return;
    if (!trigger.isConnected) {
      removeTrigger.current = null;
      if (document.activeElement === document.body) {
        const heading = document.getElementById("customer-cart-heading");
        if (heading) {
          heading.tabIndex = -1;
          heading.focus();
        }
      }
    } else if (!action.working) {
      removeTrigger.current = null;
    }
  }, [action.working, resource.data]);

  function changeQuantity(item: MenuItem, quantity: number, trigger: HTMLButtonElement) {
    if (quantity === 0 && document.activeElement === trigger) removeTrigger.current = trigger;
    update(item, quantity);
  }

  const busy = action.working || checkout.working || resource.refreshing || !!resource.error;
  const back = waterCanHref
    ? <WorkspaceBack href={waterCanHref} label="Back to Water Can" disabled={checkout.working || action.working} />
    : <WorkspaceBack spa {...customerOfferingBack()} disabled={checkout.working || action.working} />;
  const latestDelivery = resource.data?.groups.find(group => `${group.provider_id}:${group.currency}` === attemptedGroup.current)?.water_delivery;
  const deliveryChanged = priceChanged && (attemptedDelivery.current?.windows[0]?.start !== latestDelivery?.windows[0]?.start ||
    attemptedDelivery.current?.windows[0]?.end !== latestDelivery?.windows[0]?.end || attemptedDelivery.current?.state !== latestDelivery?.state);
  return <div className="workspace-page">
    <WorkspacePageHeading id="customer-cart-heading" title="Cart" scope={{ label: "Your locality", name: membership.name }}
      back={back} backAboveTitle />
    <ResourceState {...resource} label="cart"
      empty={resource.data?.lines.length === 0 && !checkout.message ? "Your cart is empty." : undefined} />
    <ActionFeedback {...action} resourceReportsRefresh announceSuccessOnly workingLabel="Updating cart…" />
    {checkout.working && !checkout.message && <FeedbackMessage tone="pending">Placing order…</FeedbackMessage>}
    {checkout.error && !checkout.message && <FeedbackMessage tone="error" ref={problem} tabIndex={-1}>
      {deliveryChanged ? "Your delivery window changed. Review the updated delivery details before confirming." : priceChanged ? "Your cart, prices, or availability changed. Check the updated total before confirming." : checkout.error}
    </FeedbackMessage>}
    {checkout.message && <FeedbackMessage tone="success" className="customer-checkout__confirmation" ref={status} tabIndex={-1}>
      {checkout.message} <ResourceLink className="workspace-inline-link" href="/app/activity">View activity</ResourceLink>
    </FeedbackMessage>}
    {resource.data === null && <p>Ordering is unavailable on this appliance.</p>}
    {resource.data?.groups.map(group => {
      const groupKey = `${group.provider_id}:${group.currency}`;
      const lines = resource.data?.lines.filter(line => line.provider_id === group.provider_id && line.currency === group.currency) ?? [];
      return <section className="offering-menu-product offering-menu-stack" key={groupKey}>
        <h2>{group.provider_name || "Provider order"}</h2>
        <WaterDelivery delivery={group.water_delivery} />
        <ul className="offering-menu-list">{lines.map(line => <li className="offering-menu-row customer-checkout__line" key={line.id}>
          <div className="customer-checkout__item"><strong>{line.name}{line.variant && ` · ${line.variant}`}</strong><div>{line.available
            ? `${money(line.price_minor, line.currency)}${line.quantity > 1 ? " each" : ""}`
            : "Unavailable"}{priceChanged && previousPrices.current.has(line.id) && previousPrices.current.get(line.id) !== `${line.currency}:${line.price_minor}` && <span> · Price updated</span>}</div>
            {line.available && <PriceAdjustment item={line} />}</div>
          <Quantity label={line.name} value={line.quantity} disabled={busy || !line.available} onChange={(qty, trigger) => changeQuantity(line, qty, trigger)} />
          {!line.available && <button type="button" className="button button--secondary" aria-disabled={busy || undefined} onClick={event => { if (!busy) changeQuantity(line, 0, event.currentTarget); }}>Remove</button>}
        </li>)}</ul>
        <div className="offering-menu-row customer-checkout__total"><div><span className="workspace-muted">Order total</span><br /><strong>{group.quote ? money(group.total_minor, group.currency) : "Pending refresh"}</strong></div>
          <button type="button" className="button button--primary" disabled={!group.available || busy} onClick={() => {
            const intent = JSON.stringify([groupKey, group.quote]);
            const key = keys.current.get(intent) ?? randomUUID();
            keys.current.set(intent, key);
            previousPrices.current = new Map(lines.map(line => [line.id, `${line.currency}:${line.price_minor}`]));
            setPriceChanged(false);
            attemptedGroup.current = groupKey;
            attemptedDelivery.current = group.water_delivery;
            const delivery = group.water_delivery?.windows[0];
            void checkout.run(async () => {
              try { return await commerceAPI.checkout(zone, group, key, ""); }
              catch (error) {
                if (error instanceof ApiError && error.status === 409) setPriceChanged(true);
                throw error;
              }
            }, async () => {
              await resource.invalidate([customerResources.orders], false, false);
              return await resource.reconcile();
            }, delivery ? `Order placed for ${deliveryDateTime(delivery)}.` : "Order placed.", async () => {
              await resource.invalidate([customerResources.orders], false, false);
              return await resource.retry();
            });
          }}>Confirm order</button>
        </div>
      </section>;
    })}
  </div>;
}
