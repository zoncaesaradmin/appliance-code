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
import { waterCanCheckout } from "../../lib/waterCanCheckout";
import { customerResources } from "../customer/resources";
import { useCustomerOfferingContext } from "../customer/OfferingContext";
import { customerOfferingBack } from "../customer/routes";
import { commerceAPI, money, type Menu, type MenuItem, type MenuPage } from "./api";
import { useCustomerCart } from "./useCustomerCart";
import "./commerce.css";

function PriceAdjustment({ item }: { item: MenuItem }) {
  const adjustment = item.customer_adjustment_minor;
  if (!adjustment || item.base_price_minor === undefined) return null;
  return <small className="workspace-muted"> · {money(item.base_price_minor, item.currency)} base {adjustment > 0 ? "+" : "−"} {money(Math.abs(adjustment), item.currency)} per can</small>;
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
    <ResourceState {...resource} label="offerings"
      empty={resource.data && !offerings.size && !cursor ? "No offerings are available in this zonity right now." : undefined} />
    {offerings.size > 0 ? <ul className="offering-menu-list">
      {[...offerings].map(([slug, name]) => {
        const app = installedMiniApp("customer", slug);
        const label = <>{name}<span aria-hidden="true">›</span></>;
        return <li key={slug}>{app
          ? <a className="offering-menu-entry" href={customerAppLink(app.path, zone)}>{label}</a>
          : <ResourceLink className="offering-menu-entry" href={`/app/offerings/${slug}`}>{label}</ResourceLink>}</li>;
      })}
    </ul> : resource.data === null && !error && !resource.refreshing && <p>Offerings are unavailable right now.</p>}
    {cursor && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => void action.run(() => commerceAPI.menus(zone, "", cursor), page => { setExtra(current => [...current, ...page.menus]); setAfter(page.next_cursor ?? null); }, "")}>More offerings</button>}
    <ActionFeedback {...action} workingLabel="Loading more offerings…" />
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
    <WorkspacePageHeading title={<>{directoryOptions[0]?.name ?? "Offering menu"}{selected?.provider_name && <> <span className="customer-menu-provider">(by {selected.provider_name})</span></>}</>}
      scope={{ label: "Your locality", name: membership.name }} back={<WorkspaceBack spa {...customerOfferingBack()} />} />
    <ResourceState {...directory} label="offering menu"
      empty={directory.data && !directoryOptions.length && !cursor ? "No providers have an offering menu in this zonity yet." : undefined} />
    {directory.data === null && !directory.error && <p>Offerings are unavailable right now.</p>}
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
    <ResourceState {...resource} label="cart" quiet />
    {!products.size && !cursor && <FeedbackMessage tone="empty">This provider has no items available here.</FeedbackMessage>}
    <ul className="offering-menu-list">{[...products].map(([id, variants]) => <CustomerMenuProduct key={id} variants={variants} quantities={quantities} canEdit={canEdit} update={update} />)}</ul>
    {cursor && <button type="button" className="button button--secondary" disabled={moreAction.working} onClick={() => void moreAction.run(() => commerceAPI.menu(zone, menu.offering_slug, menu.provider_id, cursor), next => {
      setMore({ first: page, items: [...continuation?.items ?? [], ...next.items], next: next.next_item });
    }, "")}>More items</button>}
    <ActionFeedback {...action} />
    <ActionFeedback {...moreAction} workingLabel="Loading more items…" />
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
        <span>{item.variant && <strong>{item.variant} · </strong>}{money(item.price_minor, item.currency)}<PriceAdjustment item={item} /></span>
        <Quantity label={`${item.name} ${item.variant}`.trim()} value={quantities.get(item.id) ?? 0} disabled={!canEdit} onChange={value => update(item.id, value)} />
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

type CartReview = { groupKey: string; quote: string };

export function CustomerCart() {
  const membership = useCustomerOfferingContext();
  const zone = membership.zone_id;
  const account = membership.operator_account_id ?? "";
  const handoff = waterCanCheckout(zone, account);
  const { resource, action, update } = useCart(zone, account);
  const checkout = useAction();
  const keys = useRef(new Map<string, string>());
  const [reviewed, setReviewed] = useState<CartReview | undefined>(() => history.state?.customerCartReview ?? undefined);
  const [detailsByGroup, setDetailsByGroup] = useState<Record<string, string>>(() => handoff?.read() ?? {});
  const [priceChanged, setPriceChanged] = useState(false);
  const previousPrices = useRef(new Map<string, string>());
  const status = useRef<HTMLParagraphElement>(null);
  const problem = useRef<HTMLParagraphElement>(null);
  const reviewHeading = useRef<HTMLHeadingElement>(null);
  const reviewOpener = useRef<HTMLButtonElement | null>(null);
  const focusReviewHeading = useRef(false);
  const focusReviewOpener = useRef(false);
  const removeTrigger = useRef<HTMLButtonElement | null>(null);
  useEffect(() => { if (checkout.message) status.current?.focus(); }, [checkout.message]);
  useEffect(() => { if (priceChanged && checkout.error) problem.current?.focus(); }, [checkout.error, priceChanged]);
  useEffect(() => {
    const restoreReview = () => {
      if (location.pathname !== "/app/cart") return;
      const review = history.state?.customerCartReview;
      focusReviewHeading.current = !!review;
      focusReviewOpener.current = !review;
      setReviewed(review ?? undefined);
    };
    window.addEventListener("popstate", restoreReview);
    return () => window.removeEventListener("popstate", restoreReview);
  }, []);
  useEffect(() => {
    if (reviewed && focusReviewHeading.current) {
      focusReviewHeading.current = false;
      reviewHeading.current?.focus();
    }
    else if (focusReviewOpener.current) {
      focusReviewOpener.current = false;
      reviewOpener.current?.focus();
    }
  }, [reviewed]);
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

  function clearReview() {
    if (history.state?.customerCartReviewStep)
      history.replaceState({ ...history.state, customerCartReview: null }, "");
    setReviewed(undefined);
  }

  function updateDetails(groupKey: string, details: string) {
    const next = { ...detailsByGroup };
    if (details) next[groupKey] = details;
    else delete next[groupKey];
    setDetailsByGroup(next);
    handoff?.write(next);
  }

  function changeQuantity(id: string, quantity: number, trigger: HTMLButtonElement) {
    if (quantity === 0 && document.activeElement === trigger) removeTrigger.current = trigger;
    clearReview();
    update(id, quantity);
  }

  const busy = action.working || checkout.working || resource.refreshing || !!resource.error;
  const reviewingOrder = resource.data?.groups.some(group =>
    reviewed?.groupKey === `${group.provider_id}:${group.currency}` && reviewed.quote === group.quote);
  return <div className="workspace-page customer-checkout">
    <WorkspacePageHeading id="customer-cart-heading" title="Cart" scope={{ label: "Your locality", name: membership.name }}
      back={handoff && !reviewingOrder && <WorkspaceBack href={handoff.href} label="Back to Water Can" disabled={busy} />}>
      {!handoff && <ResourceLink className="workspace-inline-link" href="/app/offerings">Continue browsing</ResourceLink>}
    </WorkspacePageHeading>
    <ResourceState {...resource} label="cart"
      empty={resource.data?.lines.length === 0 && !checkout.message ? "Your cart is empty." : undefined} />
    <ActionFeedback working={action.working} error={action.error} message="" />
    {checkout.working && !checkout.message && <FeedbackMessage tone="pending">Placing order…</FeedbackMessage>}
    {checkout.error && <FeedbackMessage tone="error" ref={problem} tabIndex={-1}>
      {priceChanged ? "Your cart, prices, or availability changed. Review the updated order before placing it." : checkout.error}
    </FeedbackMessage>}
    {checkout.message && <FeedbackMessage tone="success" className="customer-checkout__confirmation" ref={status} tabIndex={-1}>
      {checkout.message} <ResourceLink className="workspace-inline-link" href="/app/activity">View activity</ResourceLink>
    </FeedbackMessage>}
    {resource.data === null && <p>Ordering is unavailable on this appliance.</p>}
    {resource.data?.groups.map(group => {
      const groupKey = `${group.provider_id}:${group.currency}`;
      const reviewing = reviewed?.groupKey === groupKey && reviewed.quote === group.quote;
      const details = detailsByGroup[groupKey] ?? "";
      const lines = resource.data?.lines.filter(line => line.provider_id === group.provider_id && line.currency === group.currency) ?? [];
      return <section className="offering-menu-product offering-menu-stack" key={groupKey}>
        <h2>{group.provider_name || "Provider order"}</h2>
        <ul className="offering-menu-list">{lines.map(line => <li className="offering-menu-row customer-checkout__line" key={line.id}>
          <div className="customer-checkout__item"><strong>{line.name}{line.variant && ` · ${line.variant}`}</strong><div>{line.available
            ? `${money(line.price_minor, line.currency)}${line.quantity > 1 ? " each" : ""}`
            : "Unavailable"}{priceChanged && previousPrices.current.has(line.id) && previousPrices.current.get(line.id) !== `${line.currency}:${line.price_minor}` && <span> · Price updated</span>}</div>
            {line.available && <PriceAdjustment item={line} />}</div>
          <Quantity label={line.name} value={line.quantity} disabled={busy || !line.available} onChange={(qty, trigger) => changeQuantity(line.id, qty, trigger)} />
          {!line.available && <button type="button" className="button button--secondary" aria-disabled={busy || undefined} onClick={event => { if (!busy) changeQuantity(line.id, 0, event.currentTarget); }}>Remove</button>}
        </li>)}</ul>
        {reviewing && <div className="customer-checkout__review">
          <div className="workspace-heading-with-back">
            <WorkspaceBack label="Back to cart" onBack={() => history.back()} disabled={checkout.working} />
            <h3 ref={reviewHeading} tabIndex={-1}>Review your order</h3>
          </div>
          <label className="workspace-field">Additional instructions (optional)
            <textarea className="workspace-input" value={details} maxLength={300} disabled={checkout.working}
              onChange={event => updateDetails(groupKey, event.target.value)} />
          </label>
        </div>}
        <div className="offering-menu-row customer-checkout__total"><div><span className="workspace-muted">Order total</span><br /><strong>{money(group.total_minor, group.currency)}</strong></div>
          {!reviewing ? <button type="button" className="button button--primary" disabled={!group.available || busy} onClick={event => {
            checkout.clearFeedback();
            reviewOpener.current = event.currentTarget;
            focusReviewHeading.current = true;
            const review = { groupKey, quote: group.quote };
            const entry = { ...history.state, customerCartReviewStep: true, customerCartReview: review };
            if (history.state?.customerCartReviewStep) history.replaceState(entry, "");
            else history.pushState(entry, "");
            setReviewed(review);
            setPriceChanged(false);
          }}>Review order</button>
            : <button type="button" className="button button--primary" disabled={!group.available || busy} onClick={() => {
              const intent = JSON.stringify([group.quote, details.trim()]);
              const key = keys.current.get(intent) ?? randomUUID(); keys.current.set(intent, key);
              previousPrices.current = new Map(lines.map(line => [line.id, `${line.currency}:${line.price_minor}`]));
              void checkout.run(async () => {
                try { return await commerceAPI.checkout(zone, group, key, details.trim()); }
                catch (error) { if (error instanceof ApiError && error.status === 409) { clearReview(); setPriceChanged(true); } throw error; }
              }, async () => {
                clearReview();
                updateDetails(groupKey, "");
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
