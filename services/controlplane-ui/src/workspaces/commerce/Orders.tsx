import type React from "react";
import { useState } from "react";
import { ApiError } from "../../platform/api/transport";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { customerResources } from "../customer/resources";
import { useCustomerPurchases } from "../customer/useCustomerPurchases";
import { providerResources } from "../provider/resources";
import { useProviderOfferings } from "../provider/useOfferings";
import { commerceAPI, money, type Order, type OrderPage, type WorkFilters } from "./api";
import { orderStatusLabel, orderStatusLabels } from "./orderStatus";
import "./commerce.css";

const nextStatuses: Record<string, string[]> = { submitted: ["accepted", "acknowledged", "declined"], acknowledged: ["accepted", "declined"], accepted: ["fulfilled", "cancelled"] };
const nextLabels: Record<string, string> = { acknowledged: "Acknowledge", accepted: "Accept", declined: "Decline", fulfilled: "Mark completed", cancelled: "Cancel order" };
const allOrders = { offering: "", status: "" };

export function ProviderWork({ provider, businessName, canFulfill }: { provider: string; businessName: string; canFulfill: boolean }) {
  const { catalog } = useProviderOfferings(provider);
  const query = new URLSearchParams(window.location.search);
  const requested = query.get("status") ?? "";
  const [filters, setFilters] = useState<WorkFilters>({ offering: query.get("offering") ?? "", status: Object.hasOwn(orderStatusLabels, requested) ? requested : "" });
  const offerings = new Map(catalog.data?.map(item => [item.slug, item.name]));
  const load = (cursor: string, signal?: AbortSignal) => commerceAPI.work(provider, filters, cursor, signal);
  const resource = useResource<OrderPage | null>(async signal => {
    try { return await load("", signal); }
    catch (error) {
      if (error instanceof ApiError && error.status === 404) return null;
      throw error;
    }
  }, { key: ["provider", "orders", provider, filters.offering, filters.status], staleTime: 0 });
  return <OrderListContent key={JSON.stringify(filters)} provider={provider} businessName={businessName} canFulfill={canFulfill} filters={filters} offerings={offerings} onFilter={setFilters} resource={resource} loadMore={load} />;
}

export function OrderList() {
  const resource = useCustomerPurchases();
  if (resource.data === null && !resource.error) return <section className="mobile-workspace__page offering-menu-stack">
    <h1>Activity</h1>
    <ResourceState {...resource} label="activity" />
    <p className="workspace-muted">Order activity is unavailable on this appliance.</p>
  </section>;
  return <OrderListContent resource={resource} loadMore={commerceAPI.activity} />;
}

function OrderListContent({ resource, loadMore, provider, businessName, canFulfill = false, filters = allOrders, offerings, onFilter }: {
  resource: ReturnType<typeof useCustomerPurchases>; loadMore: (cursor: string) => Promise<OrderPage>;
  provider?: string; businessName?: string; canFulfill?: boolean; filters?: WorkFilters; offerings?: Map<string, string>; onFilter?: (next: WorkFilters) => void;
}) {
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
  const empty = resource.data && !resource.refreshing && !resource.error && groups.size === 0 && !cursor;
  return <section className={`mobile-workspace__page offering-menu-stack${provider ? " provider-work" : ""}`}>
    {provider ? <header className="provider-work__heading">
      <div className="workspace-scope"><span className="workspace-scope__label">Business</span><strong className="workspace-scope__name">{businessName}</strong></div>
      <h1>Work</h1>
      {!canFulfill && <p className="workspace-muted">You can view orders for this business.</p>}
    </header> : <h1>Activity</h1>}
    <ResourceState {...resource} label={provider ? "work" : "activity"} />
    {empty && !provider && <p className="workspace-muted">No activity yet.</p>}
    {provider && resource.data === null && !resource.error && <p className="workspace-muted">Work is unavailable on this appliance.</p>}
    {provider && (groups.size > 0 || filtered) && onFilter && <div className="provider-work__filters" role="group" aria-label="Order filters">
      <label className="workspace-field">Offering<select className="workspace-input" value={filters.offering} onChange={event => onFilter({ ...filters, offering: event.target.value })}><option value="">All offerings</option>{[...availableOfferings].map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
      <label className="workspace-field">Status<select className="workspace-input" value={filters.status} onChange={event => onFilter({ ...filters, status: event.target.value })}><option value="">All statuses</option>{Object.entries(orderStatusLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
    </div>}
    {provider && empty && <p className="workspace-muted">{filtered ? "No orders match these filters." : "No work orders yet."}</p>}
    {[...groups].map(([purchase, items]) => <section className={`offering-menu-product${provider ? " provider-work__order" : " customer-order"}`} key={purchase}>
      <header className="customer-order__header">
        <strong>Order {purchase.slice(0, 8).toUpperCase()}</strong>
        <time dateTime={items[0].created_at}>{new Date(items[0].created_at).toLocaleString(undefined, provider ? { dateStyle: "medium" } : { dateStyle: "medium", timeStyle: "short" })}</time>
      </header>
      {items.map(order => <details key={order.id}>
        <summary>{provider ? <span className="provider-work__order-summary">
          <strong>{order.offering_name}</strong>
          <span className={`workspace-status workspace-status--${["submitted", "acknowledged"].includes(order.status) ? "warning" : "neutral"}`}>{orderStatusLabel(order.status)}</span>
        </span> : <span className="customer-order__summary">
          <strong>{order.offering_name}</strong><span className="sr-only"> · </span>
          <span className={`workspace-status workspace-status--${order.status === "fulfilled" ? "success" : "neutral"}`}>{orderStatusLabel(order.status)}</span>
        </span>}</summary>
        <div className="customer-order__details">
          {provider && order.fulfillment_details && <p>{order.fulfillment_details}</p>}
          {!provider && order.provider_name && <p className="customer-order__provider">{order.provider_name}</p>}
          <ul className="offering-menu-list">{order.lines.map(line => <li className="offering-menu-row" key={line.line_number}><span>{line.quantity} × {line.offering_name}</span>{money(line.line_total_minor, order.currency)}</li>)}</ul>
          <div className="offering-menu-row">{!provider && <span>Total</span>}<strong>{money(order.total_minor, order.currency)}</strong>
            {provider && canFulfill && Object.hasOwn(nextStatuses, order.status) && <div className="offering-menu-quantity">{nextStatuses[order.status].map(next => (
              <button className={`button button--${next === "accepted" || next === "fulfilled" ? "primary" : "secondary"}`}
                key={next} type="button" disabled={action.working || resource.refreshing || !!resource.error}
                onClick={() => changeStatus(order, next)}>{nextLabels[next]}</button>
            ))}</div>}
          </div>
          {provider && order.feedback && <FeedbackDetails feedback={order.feedback} />}
          {!provider && order.status === "fulfilled" && <CustomerFeedback key={order.id} order={order}
            readPending={resource.refreshing || !!resource.error} onSaved={async feedback => {
            const applyFeedback = (items: Order[]) => items.map(item => item.id === order.id ? { ...item, feedback } : item);
            resource.update(current => current && { ...current, orders: applyFeedback(current.orders) });
            setMore(applyFeedback);
            await resource.invalidate([customerResources.orders], false, false);
            return resource.reconcile();
          }} />}
        </div>
      </details>)}
    </section>)}
    {cursor && <button className="button button--secondary" type="button" disabled={action.working} onClick={() => void action.run(() => loadMore(cursor), page => { setMore(current => [...current, ...page.orders]); setAfter(page.next_cursor ?? null); }, "")}>More orders</button>}
    {action.message && <p role="status">{action.message}</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </section>;
}

function FeedbackDetails({ feedback }: { feedback: NonNullable<Order["feedback"]> }) {
  return <div className="order-feedback__saved">
    <strong>Customer feedback</strong>
    {feedback.rating && <span>{feedback.rating} / 5</span>}
    {feedback.not_served && <span>Order not served</span>}
    {feedback.comment && <p>{feedback.comment}</p>}
  </div>;
}

function CustomerFeedback({ order, readPending, onSaved }: {
  order: Order;
  readPending: boolean;
  onSaved: (feedback: NonNullable<Order["feedback"]>) => Promise<unknown>;
}) {
  const [editing, setEditing] = useState(false);
  const [rating, setRating] = useState(order.feedback?.rating?.toString() ?? "");
  const [notServed, setNotServed] = useState(order.feedback?.not_served ?? false);
  const [comment, setComment] = useState(order.feedback?.comment ?? "");
  const action = useAction();
  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (readPending || action.working) return;
    const feedback = { ...(rating ? { rating: Number(rating) } : {}), not_served: notServed, comment: comment.trim() };
    void action.run(() => commerceAPI.saveFeedback({ order_id: order.id, ...feedback }), async () => {
      const result = await onSaved(feedback);
      setEditing(false);
      return result;
    }, "Feedback saved.");
  }
  return <div className="order-feedback">
    {!editing && <button type="button" className="button button--secondary" disabled={readPending} onClick={() => {
      setRating(order.feedback?.rating?.toString() ?? "");
      setNotServed(order.feedback?.not_served ?? false);
      setComment(order.feedback?.comment ?? "");
      action.clearFeedback();
      setEditing(true);
    }}>{order.feedback ? "Edit feedback" : "Give feedback"}</button>}
    {editing && <form className="workspace-form" onSubmit={submit}>
      <label className="workspace-field">Rating (optional)
        <select className="workspace-input" value={rating} onChange={event => setRating(event.target.value)}>
          <option value="">No rating</option>{[1, 2, 3, 4, 5].map(value => <option value={value} key={value}>{value} / 5</option>)}
        </select>
      </label>
      <label className="workspace-actions"><input type="checkbox" checked={notServed} onChange={event => setNotServed(event.target.checked)} /> Order not served</label>
      <label className="workspace-field">Feedback (optional)<textarea className="workspace-input" maxLength={500} value={comment} onChange={event => setComment(event.target.value)} /></label>
      <div className="offering-menu-quantity"><button className="button button--primary" disabled={readPending || action.working || (!rating && !notServed && !comment.trim())}>Send feedback</button>
        <button type="button" className="button button--secondary" disabled={action.working} onClick={() => setEditing(false)}>Cancel</button></div>
    </form>}
    <ActionFeedback {...action} />
  </div>;
}
