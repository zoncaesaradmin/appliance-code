import { useState } from "react";
import { ApiError } from "../../platform/api/transport";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { customerResources } from "../customer/resources";
import { providerResources } from "../provider/resources";
import { useProviderOfferings } from "../provider/useOfferings";
import { commerceAPI, money, type Order, type WorkFilters } from "./api";
import "./commerce.css";

const labels: Record<string, string> = { submitted: "Submitted", acknowledged: "Acknowledged", accepted: "Accepted", declined: "Declined", fulfilled: "Completed", cancelled: "Cancelled" };
const nextStatuses: Record<string, string[]> = { submitted: ["acknowledged", "accepted", "declined"], acknowledged: ["accepted", "declined"], accepted: ["fulfilled", "cancelled"] };
const nextLabels: Record<string, string> = { acknowledged: "Acknowledge", accepted: "Accept", declined: "Decline", fulfilled: "Mark completed", cancelled: "Cancel order" };
const allOrders = { offering: "", status: "" };

export function ProviderWork({ provider, canFulfill }: { provider: string; canFulfill: boolean }) {
  const { catalog } = useProviderOfferings(provider);
  const query = new URLSearchParams(window.location.search);
  const requested = query.get("status") ?? "";
  const [filters, setFilters] = useState<WorkFilters>({ offering: query.get("offering") ?? "", status: Object.hasOwn(labels, requested) ? requested : "" });
  const offerings = new Map(catalog.data?.map(item => [item.slug, item.name]));
  return <OrderList key={JSON.stringify(filters)} provider={provider} canFulfill={canFulfill} filters={filters} offerings={offerings} onFilter={setFilters} />;
}

export function OrderList({ provider, canFulfill = false, filters = allOrders, offerings, onFilter }: {
  provider?: string; canFulfill?: boolean; filters?: WorkFilters; offerings?: Map<string, string>; onFilter?: (next: WorkFilters) => void;
}) {
  const keys = provider ? ["provider", "orders", provider, filters.offering, filters.status] : customerResources.orders;
  const load = (cursor = "", signal?: AbortSignal) => provider ? commerceAPI.work(provider, filters, cursor, signal) : commerceAPI.activity(cursor, signal);
  const resource = useResource(async signal => {
    try { return await load("", signal); }
    catch (error) {
      if (error instanceof ApiError && error.status === 404) return { orders: [], next_cursor: undefined };
      throw error;
    }
  }, { key: keys, staleTime: 0 });
  const [more, setMore] = useState<Order[]>([]);
  const [after, setAfter] = useState<string | null>();
  const cursor = after === undefined ? resource.data?.next_cursor : after;
  const action = useAction();
  const orders = new Map([...more, ...resource.data?.orders ?? []].map(order => [order.id, order]));
  const availableOfferings = new Map(offerings);
  const groups = new Map<string, Order[]>();
  for (const order of [...resource.data?.orders ?? [], ...more]) {
    const group = groups.get(order.purchase_id) ?? [];
    if (!group.some(item => item.id === order.id)) group.push(orders.get(order.id) ?? order);
    groups.set(order.purchase_id, group);
    if (order.offering_slug) availableOfferings.set(order.offering_slug, order.offering_name);
  }
  if (filters.offering && !availableOfferings.has(filters.offering)) availableOfferings.set(filters.offering, filters.offering);
  function changeStatus(order: Order, next: string) {
    if (!provider) return;
    const refresh = async () => { setMore([]); setAfter(undefined); return await resource.retry(); };
    void action.run(() => commerceAPI.setStatus(provider, order, next), async () => {
      await resource.invalidate([providerResources.orderStatistics(provider), ["provider", "orders", provider]], false, false);
      return await refresh();
    }, "Status updated.", refresh);
  }
  const filtered = Boolean(filters.offering || filters.status);
  return <section className="mobile-workspace__page offering-menu-stack">
    <h1 className="sr-only">{provider ? "Work" : "Activity"}</h1>
    <ResourceState {...resource} label={provider ? "work" : "activity"} />
    {!provider && resource.data && !resource.refreshing && !resource.error && groups.size === 0 && !cursor && <p className="workspace-muted">No activity yet.</p>}
    {provider && (groups.size > 0 || filtered) && onFilter && <div className="offering-menu-quantity">
      <label className="workspace-field">Offering<select className="workspace-input" value={filters.offering} onChange={event => onFilter({ ...filters, offering: event.target.value })}><option value="">All offerings</option>{[...availableOfferings].map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
      <label className="workspace-field">Status<select className="workspace-input" value={filters.status} onChange={event => onFilter({ ...filters, status: event.target.value })}><option value="">All statuses</option>{Object.entries(labels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
    </div>}
    {provider && filtered && resource.data && groups.size === 0 && <p>No orders match these filters.</p>}
    {[...groups].map(([purchase, items]) => <section className={`offering-menu-product${provider ? "" : " customer-order"}`} key={purchase}>
      <header className={provider ? undefined : "customer-order__header"}>
        <strong>Order {purchase.slice(0, 8).toUpperCase()}</strong>
        <time dateTime={items[0].created_at}>{provider ? new Date(items[0].created_at).toLocaleDateString() : new Date(items[0].created_at).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" })}</time>
      </header>
      {provider && items[0].fulfillment_details && <p>{items[0].fulfillment_details}</p>}
      {items.map(order => <details key={order.id}>
        <summary>{order.offering_name} · {labels[order.status] ?? order.status}</summary>
        <div className={provider ? undefined : "customer-order__details"}>
          {!provider && order.provider_name && <p className="customer-order__provider">{order.provider_name}</p>}
          <ul className="offering-menu-list">{order.lines.map(line => <li className="offering-menu-row" key={line.line_number}><span>{line.quantity} × {line.offering_name}</span>{money(line.line_total_minor, order.currency)}</li>)}</ul>
          <div className="offering-menu-row">{!provider && <span>Total</span>}<strong>{money(order.total_minor, order.currency)}</strong>
            {provider && canFulfill && <div className="offering-menu-quantity">{(nextStatuses[order.status] ?? []).map(next => <button className="button button--secondary" key={next} type="button" disabled={action.working} onClick={() => changeStatus(order, next)}>{nextLabels[next]}</button>)}</div>}
          </div>
        </div>
      </details>)}
    </section>)}
    {cursor && <button className="button button--secondary" type="button" disabled={action.working} onClick={() => void action.run(() => load(cursor), page => { setMore(current => [...current, ...page.orders]); setAfter(page.next_cursor ?? null); }, "")}>More orders</button>}
    {action.message && <p role="status">{action.message}</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </section>;
}
