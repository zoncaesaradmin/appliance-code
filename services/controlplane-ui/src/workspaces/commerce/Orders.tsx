import type React from "react";
import { useCallback, useEffect, useState } from "react";
import { ApiError } from "../../platform/api/transport";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../../platform/components/AsyncFeedback";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { useAction, useResource } from "../../platform/useResource";
import { customerResources } from "../customer/resources";
import { useCustomerPurchases } from "../customer/useCustomerPurchases";
import { providerResources } from "../provider/resources";
import { useProviderOfferings } from "../provider/useOfferings";
import { commerceAPI, money, type DeliveredLine, type Order, type OrderPage, type WorkFilters } from "./api";
import { orderStatusLabel, orderStatusLabels } from "./orderStatus";
import { WaterKhata } from "./WaterKhata";
import "./commerce.css";

const nextStatuses: Record<string, string[]> = { submitted: ["accepted", "acknowledged", "declined"], acknowledged: ["accepted", "declined"], accepted: ["fulfilled", "cancelled"] };
const nextLabels: Record<string, string> = { acknowledged: "Acknowledge", accepted: "Accept", declined: "Decline", fulfilled: "Mark completed", cancelled: "Cancel order" };
const allOrders = { offering: "", status: "" };

export function ProviderWork({ provider, canFulfill, canManage }: {
  provider: string; canFulfill: boolean; canManage: boolean;
}) {
  const { catalog } = useProviderOfferings(provider);
  const query = new URLSearchParams(window.location.search);
  const requested = query.get("status");
  const [filters, setFilters] = useState<WorkFilters>({
    offering: query.get("offering") ?? "",
    status: requested !== null && (requested === "" || Object.hasOwn(orderStatusLabels, requested)) ? requested : "open"
  });
  const offerings = new Map(catalog.data?.map(item => [item.slug, item.name]));
  const { offering, status } = filters;
  const load = useCallback((cursor: string, signal?: AbortSignal, selectedStatus = status) =>
    commerceAPI.work(provider, { offering, status: selectedStatus }, cursor, signal), [provider, offering, status]);
  const resource = useResource<(OrderPage & { openFilterUnavailable?: true }) | null>(async signal => {
    try { return await load("", signal); }
    catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 404) return null;
        if (status === "open" && error.status === 400) {
          // Older offering services only support individual statuses.
          return { ...await load("", signal, ""), openFilterUnavailable: true };
        }
      }
      throw error;
    }
  }, { key: ["provider", "orders", provider, filters.offering, filters.status], staleTime: 0 });
  const openFilterUnavailable = !!resource.data?.openFilterUnavailable;
  const effectiveStatus = openFilterUnavailable ? "" : status;
  const loadMore = useCallback((cursor: string, signal?: AbortSignal) =>
    load(cursor, signal, effectiveStatus), [load, effectiveStatus]);
  return <OrderListContent key={JSON.stringify(filters)} provider={provider} canFulfill={canFulfill} canManage={canManage}
    filters={{ offering, status: effectiveStatus }} offerings={offerings} onFilter={setFilters}
    openFilterUnavailable={openFilterUnavailable} resource={resource} loadMore={loadMore} />;
}

export function OrderList() {
  const resource = useCustomerPurchases();
  if (resource.data === null && !resource.error) return <section className="workspace-page">
    <WorkspacePageHeading title="Activity" />
    <ResourceState {...resource} label="activity" />
    <p className="workspace-muted">Order activity is unavailable on this appliance.</p>
  </section>;
  return <OrderListContent resource={resource} loadMore={commerceAPI.activity} />;
}

function OrderListContent({ resource, loadMore, provider, canFulfill = false, canManage = false, filters = allOrders, offerings, onFilter, openFilterUnavailable = false }: {
  resource: ReturnType<typeof useCustomerPurchases>; loadMore: (cursor: string, signal?: AbortSignal) => Promise<OrderPage>;
  provider?: string; canFulfill?: boolean; canManage?: boolean; filters?: WorkFilters; offerings?: Map<string, string>;
  onFilter?: (next: WorkFilters) => void; openFilterUnavailable?: boolean;
}) {
  const [pages, setPages] = useState<OrderPage[]>([]);
  const [completing, setCompleting] = useState<string>();
  const [waterDialog, setWaterDialog] = useState<{ orderID: string; opener: HTMLButtonElement }>();
  const cursor = pages.length ? pages.at(-1)?.next_cursor : resource.data?.next_cursor;
  const action = useAction();
  const { retry } = resource;
  const more = pages.flatMap(page => page.orders);
  const orders = new Map([...more, ...resource.data?.orders ?? []].map(order => [order.id, order]));
  const hasOpenWaterOrder = [...orders.values()].some(order =>
    order.offering_slug === "water-can" && Object.hasOwn(nextStatuses, order.status));
  useEffect(() => {
    if (!hasOpenWaterOrder || action.working) return;
    const lifetime = new AbortController();
    let refreshing = false;
    async function refresh() {
      if (refreshing || document.visibilityState === "hidden") return;
      refreshing = true;
      try {
        const first = await retry();
        const orders = first.data as OrderPage | null | undefined;
        if (!orders || first.error || !pages.length || lifetime.signal.aborted) return;
        const refreshed: OrderPage[] = [];
        let next = orders.next_cursor;
        while (next && refreshed.length < pages.length) {
          const page = await loadMore(next, lifetime.signal);
          refreshed.push(page);
          next = page.next_cursor;
        }
        if (!lifetime.signal.aborted) setPages(refreshed);
      } catch {
        // Retain already loaded pages so a subsequent focus can retry the read.
      } finally {
        refreshing = false;
      }
    }
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      lifetime.abort();
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [action.working, hasOpenWaterOrder, loadMore, pages.length, retry]);
  const availableOfferings = new Map(offerings);
  const groups = new Map<string, Order[]>();
  for (const order of [...resource.data?.orders ?? [], ...more]) {
    const group = groups.get(order.purchase_id) ?? [];
    if (!group.some(item => item.id === order.id)) group.push(orders.get(order.id) ?? order);
    groups.set(order.purchase_id, group);
    if (order.offering_slug) availableOfferings.set(order.offering_slug, order.offering_name);
  }
  if (filters.offering && !availableOfferings.has(filters.offering)) availableOfferings.set(filters.offering, filters.offering);
  function changeStatus(order: Order, next: string, delivered?: DeliveredLine[]) {
    if (!provider) return;
    const refresh = async () => { setPages([]); return await retry(); };
    void action.run(() => commerceAPI.setStatus(provider, order, next, delivered), async () => {
      setCompleting(undefined);
      await resource.invalidate([providerResources.orderStatistics(provider), ["provider", "orders", provider]], false, false);
      return await refresh();
    }, "Status updated.", refresh);
  }
  const filtered = Boolean(filters.offering || (filters.status && filters.status !== "open"));
  const empty = resource.data && !resource.refreshing && !resource.error && groups.size === 0 && !cursor;
  return <section className="workspace-page">
    {provider ? <h1 className="sr-only">Work</h1> : <WorkspacePageHeading title="Activity" />}
    {provider && !canFulfill && <p className="workspace-muted">You can view orders for this business.</p>}
    {provider && resource.data === null && !resource.error && <p className="workspace-muted">Work is unavailable on this appliance.</p>}
    {provider && (resource.data || filtered) && onFilter && <div className="provider-work__filters" role="group" aria-label="Order filters">
      <label className="workspace-field">Offering<select className="workspace-input" value={filters.offering} onChange={event => onFilter({ ...filters, offering: event.target.value })}><option value="">All offerings</option>{[...availableOfferings].map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
      <label className="workspace-field">Status<select className="workspace-input" value={filters.status} onChange={event => onFilter({ ...filters, status: event.target.value })}>
        {!openFilterUnavailable && <option value="open">Open orders</option>}<option value="">All statuses</option>{Object.entries(orderStatusLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
    </div>}
    <ResourceState {...resource} label={provider ? "work" : "activity"}
      empty={empty ? (provider ? (filtered ? "No orders match these filters." : "No work orders yet.") : "No activity yet.") : undefined} />
    {[...groups].map(([purchase, items]) => <section className="workspace-resource offering-menu-product order-receipt" key={purchase}>
      <header className="customer-order__header">
        <strong className="workspace-row__title">Order {purchase.slice(0, 8).toUpperCase()}</strong>
        <time dateTime={items[0].created_at}>{new Date(items[0].created_at).toLocaleString(undefined, provider ? { dateStyle: "medium" } : { dateStyle: "medium", timeStyle: "short" })}</time>
      </header>
      {items.map(order => <details key={order.id}>
        <summary><span className="customer-order__summary">
          <strong className="workspace-row__title">{order.offering_name}</strong><span className="sr-only"> · </span>
          <StatusBadge status={order.status} label={orderStatusLabel(order.status)} />
        </span></summary>
        <div className="customer-order__details">
          {provider && order.fulfillment_details && <p>{order.fulfillment_details}</p>}
          {!provider && order.provider_name && <p className="customer-order__provider">{order.provider_name}</p>}
          <ul className="offering-menu-list">{order.lines.map(line => <li className="offering-menu-row" key={line.line_number}><span>
            {line.delivered_quantity === undefined ? `${line.quantity} × ${line.offering_name}`
              : `${line.offering_name} · ${line.delivered_quantity} of ${line.quantity} delivered`}
            {order.offering_slug === "water-can" && ` · ${money(line.unit_price_minor, order.currency)} per can`}
          </span>{money(line.delivered_quantity === undefined ? line.line_total_minor : line.delivered_quantity * line.unit_price_minor, order.currency)}</li>)}</ul>
          <div className="offering-menu-row">
            {order.delivered_total_minor !== undefined ? <span>Delivery charge</span> : !provider && <span>Total</span>}
            <strong>{money(order.delivered_total_minor ?? order.total_minor, order.currency)}</strong>
            {provider && canFulfill && completing !== order.id && Object.hasOwn(nextStatuses, order.status) && <div className="workspace-actions">{nextStatuses[order.status].map(next => (
              <button className={`button button--${next === "accepted" || next === "fulfilled" ? "primary" : "secondary"}`}
                key={next} type="button" disabled={action.working || resource.refreshing || !!resource.error}
                onClick={() => next === "fulfilled" && order.offering_slug === "water-can" ? setCompleting(order.id) : changeStatus(order, next)}>{nextLabels[next]}</button>
            ))}</div>}
          </div>
          {provider && completing === order.id && order.status === "accepted" && <WaterDeliveryForm key={order.id} order={order}
            saving={action.working || resource.refreshing || !!resource.error} onCancel={() => setCompleting(undefined)}
            onConfirm={lines => changeStatus(order, "fulfilled", lines)} />}
          {provider && order.feedback && <FeedbackDetails feedback={order.feedback} />}
          {provider && order.offering_slug === "water-can" && <div className="workspace-actions">
            <button type="button" className="button button--secondary" disabled={action.working || !!resource.error}
              onClick={event => setWaterDialog({ orderID: order.id, opener: event.currentTarget })}>Customer khata</button>
          </div>}
          {!provider && order.status === "fulfilled" && <CustomerFeedback key={order.id} order={order}
            readPending={resource.refreshing || !!resource.error} onSaved={async feedback => {
            const applyFeedback = (items: Order[]) => items.map(item => item.id === order.id ? { ...item, feedback } : item);
            resource.update(current => current && { ...current, orders: applyFeedback(current.orders) });
            setPages(current => current.map(page => ({ ...page, orders: applyFeedback(page.orders) })));
            await resource.invalidate([customerResources.orders], false, false);
            return resource.reconcile();
          }} />}
        </div>
      </details>)}
    </section>)}
    {cursor && <button className="button button--secondary" type="button" disabled={action.working} onClick={() => void action.run(() => loadMore(cursor), page => { setPages(current => [...current, page]); }, "")}>More orders</button>}
    <ActionFeedback {...action} workingLabel="Updating orders…" resourceReportsRefresh />
    {provider && waterDialog && <WaterKhata provider={provider} orderID={waterDialog.orderID} canRecord={canManage}
      opener={waterDialog.opener} onClose={() => setWaterDialog(undefined)} />}
  </section>;
}

function WaterDeliveryForm({ order, saving, onCancel, onConfirm }: {
  order: Order; saving: boolean; onCancel: () => void; onConfirm: (lines: DeliveredLine[]) => void;
}) {
  const [problem, setProblem] = useState("");
  return <form className="order-feedback" onSubmit={event => {
    event.preventDefault();
    if (saving) return;
    const values = new FormData(event.currentTarget);
    const counts = order.lines.map(line => ({ line_number: line.line_number, quantity: Number(values.get(String(line.line_number))) }));
    if (!counts.some(line => line.quantity > 0)) {
      setProblem("Enter at least one delivered can.");
      return;
    }
    setProblem("");
    onConfirm(counts);
  }}>
    <p>Enter the number of cans actually delivered for each item. Enter 0 for an undelivered item.</p>
    {order.lines.map(line => <label className="workspace-field" key={line.line_number}>
      {line.offering_name} ({line.quantity} ordered)
      <input className="workspace-input" name={String(line.line_number)} type="number" min="0" max={line.quantity} step="1" required />
    </label>)}
    {problem && <p role="alert">{problem}</p>}
    <div className="workspace-actions">
      <button type="submit" className="button button--primary" disabled={saving}>Confirm delivery</button>
      <button type="button" className="button button--secondary" disabled={saving} onClick={onCancel}>Cancel</button>
    </div>
  </form>;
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
      <label className="workspace-choice">
        <input className="workspace-choice__input" type="checkbox" checked={notServed} onChange={event => setNotServed(event.target.checked)} />
        <span>Order not served</span>
      </label>
      <label className="workspace-field">Feedback (optional)<textarea className="workspace-input" maxLength={500} value={comment} onChange={event => setComment(event.target.value)} /></label>
      <div className="workspace-actions"><button className="button button--primary" disabled={readPending || action.working || (!rating && !notServed && !comment.trim())}>Send feedback</button>
        <button type="button" className="button button--secondary" disabled={action.working} onClick={() => setEditing(false)}>Cancel</button></div>
    </form>}
    <ActionFeedback {...action} resourceReportsRefresh />
  </div>;
}
