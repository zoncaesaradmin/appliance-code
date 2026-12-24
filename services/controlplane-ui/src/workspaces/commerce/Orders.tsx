import type React from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError } from "../../platform/api/transport";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../../platform/components/AsyncFeedback";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { useAction, useResource } from "../../platform/useResource";
import { customerResources } from "../customer/resources";
import { useCustomerPurchases } from "../customer/useCustomerPurchases";
import { providerResources } from "../provider/resources";
import { useProviderOfferings } from "../provider/useOfferings";
import { commerceAPI, money, type DeliveredLine, type Order, type OrderPage, type WorkFilters } from "./api";
import { orderStatusLabel, orderStatusLabels } from "./orderStatus";
import { WaterDeliveryDayView } from "./WaterDeliverySchedule";
import { deliveryDateTime } from "./waterDeliveryTime";
import { currentDateIn } from "../../platform/timeZone";
import { WaterKhata } from "./WaterKhata";
import { WaterOrderAdjustment } from "./WaterPricing";
import "./commerce.css";

const nextStatuses: Record<string, string[]> = { submitted: ["accepted", "declined"], acknowledged: ["accepted", "declined"], accepted: ["fulfilled", "cancelled"] };
const nextLabels: Record<string, string> = { accepted: "Accept", declined: "Decline", fulfilled: "Mark completed", cancelled: "Cancel order" };
const allOrders = { offering: "", status: "" };
const maxWaterDeliveryQuantity = 1000;

export function ProviderWork({ provider, timeZone, canFulfill, canManage }: {
  provider: string; timeZone: string; canFulfill: boolean; canManage: boolean;
}) {
  const { catalog } = useProviderOfferings(provider);
  const query = new URLSearchParams(window.location.search);
  const requested = query.get("status");
  const [view, setView] = useState<"orders" | "schedule">("orders");
  const [date, setDate] = useState(() => currentDateIn(timeZone));
  const [filters, setFilters] = useState<WorkFilters>({
    offering: query.get("offering") ?? "",
    status: requested !== null && (requested === "" || Object.hasOwn(orderStatusLabels, requested)) ? requested : "open"
  });
  const offerings = new Map(catalog.data?.map(item => [item.slug, item.name]));
  const { offering, status, run } = filters;
  const load = useCallback((cursor: string, signal?: AbortSignal, selectedStatus = status) =>
    commerceAPI.work(provider, { offering, status: selectedStatus, run }, cursor, signal), [provider, offering, status, run]);
  const resource = useResource<(OrderPage & { openFilterUnavailable?: true }) | null>(async signal => {
    if (view === "schedule") return null;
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
  }, { key: ["provider", "orders", provider, offering, status, run?.zone ?? "", run?.start ?? "", run?.end ?? "", view], staleTime: 0 });
  const openFilterUnavailable = !!resource.data?.openFilterUnavailable;
  const effectiveStatus = openFilterUnavailable ? "" : status;
  const loadMore = useCallback((cursor: string, signal?: AbortSignal) =>
    load(cursor, signal, effectiveStatus), [load, effectiveStatus]);
  const water = catalog.data?.some(item => item.slug === "water-can" && (item.enabled || item.participation)) ||
    resource.data?.orders.some(order => order.offering_slug === "water-can");
  return <>
    {(water || view === "schedule") && <div className="workspace-page">
      <div className="workspace-actions" role="group" aria-label="Activity view">
        <button type="button" className="button button--secondary" aria-pressed={view === "orders"} onClick={() => setView("orders")}>Orders</button>
        <button type="button" className="button button--secondary" aria-pressed={view === "schedule"} onClick={() => setView("schedule")}>Delivery schedule</button>
      </div>
      {view === "schedule" && <WaterDeliveryDayView provider={provider} timeZone={timeZone} date={date} setDate={setDate} canManage={canManage}
        onOrders={item => {
          setFilters({ offering: "water-can", status: "", run: { start: item.start, end: item.end, zone: item.zonity.id, name: item.zonity.name } });
          setView("orders");
        }} />}
    </div>}
    {view === "orders" && <OrderListContent key={JSON.stringify(filters)} provider={provider} timeZone={timeZone} canFulfill={canFulfill} canManage={canManage}
      filters={{ offering, status: effectiveStatus, run }} offerings={offerings}
      onFilter={next => setFilters({ ...next, run: next.offering === "water-can" ? next.run : undefined })}
      openFilterUnavailable={openFilterUnavailable} resource={resource} loadMore={loadMore} />}
  </>;
}

export function OrderList({ deliveryUpdates = false }: { deliveryUpdates?: boolean }) {
  const resource = useCustomerPurchases(deliveryUpdates);
  if (resource.data === null && !resource.error) return <section className="workspace-page">
    <WorkspacePageHeading title={deliveryUpdates ? "Notifications" : "Activity"} />
    <ResourceState {...resource} label="activity" />
    <p className="workspace-muted">Order activity is unavailable on this appliance.</p>
  </section>;
  return <OrderListContent resource={resource} deliveryUpdates={deliveryUpdates}
    loadMore={deliveryUpdates ? commerceAPI.deliveryUpdates : commerceAPI.activity} />;
}

function OrderListContent({ resource, loadMore, provider, timeZone, canFulfill = false, canManage = false, filters = allOrders, offerings, onFilter, openFilterUnavailable = false, deliveryUpdates = false }: {
  resource: ReturnType<typeof useCustomerPurchases>; loadMore: (cursor: string, signal?: AbortSignal) => Promise<OrderPage>;
  provider?: string; timeZone?: string; canFulfill?: boolean; canManage?: boolean; filters?: WorkFilters; offerings?: Map<string, string>;
  onFilter?: (next: WorkFilters) => void; openFilterUnavailable?: boolean; deliveryUpdates?: boolean;
}) {
  const [pages, setPages] = useState<OrderPage[]>([]);
  const [completing, setCompleting] = useState<string>();
  const [cancelling, setCancelling] = useState<{ order: Order; opener: HTMLButtonElement }>();
  const cancelAction = useAction();
  const pageHeading = useRef<HTMLElement>(null);
  const [waterDialog, setWaterDialog] = useState<{ kind: "khata" | "adjustment"; orderID: string; opener: HTMLButtonElement }>();
  const [refreshingOrders, setRefreshingOrders] = useState(false);
  const [pageError, setPageError] = useState("");
  const activeRefresh = useRef<AbortController>();
  const runHeading = useRef<HTMLParagraphElement>(null);
  useEffect(() => { if (filters.run) runHeading.current?.focus(); }, [filters.run]);
  const cursor = pages.length ? pages.at(-1)?.next_cursor : resource.data?.next_cursor;
  const action = useAction();
  const { retry } = resource;
  const orderError = resource.error || pageError;
  const updating = action.working || resource.refreshing || refreshingOrders;
  const more = pages.flatMap(page => page.orders);
  const orders = new Map([...more, ...resource.data?.orders ?? []].map(order => [order.id, order]));
  const hasOpenWaterOrder = [...orders.values()].some(order =>
    order.offering_slug === "water-can" && Object.hasOwn(nextStatuses, order.status));
  const refreshOrders = useCallback(async (signal?: AbortSignal) => {
    const first = await retry();
    const orders = first.data as OrderPage | null | undefined;
    if (!orders || first.error || signal?.aborted) return;
    try {
      const refreshed: OrderPage[] = [];
      let next = orders.next_cursor;
      while (next && refreshed.length < pages.length) {
        const page = await loadMore(next, signal);
        refreshed.push(page);
        next = page.next_cursor;
      }
      if (signal?.aborted) return;
      if (pages.length) setPages(refreshed);
      setPageError("");
    } catch (error) {
      if (provider && !signal?.aborted) setPageError(error instanceof Error ? error.message : "Try refreshing the orders again.");
    }
  }, [loadMore, pages.length, provider, retry]);
  useEffect(() => () => activeRefresh.current?.abort(), []);
  useEffect(() => {
    if (!hasOpenWaterOrder || action.working || refreshingOrders || waterDialog?.kind === "adjustment") return;
    const lifetime = new AbortController();
    let refreshing = false;
    async function refresh() {
      if (refreshing || document.visibilityState === "hidden") return;
      refreshing = true;
      try { await refreshOrders(lifetime.signal); }
      finally { refreshing = false; }
    }
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      lifetime.abort();
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [action.working, hasOpenWaterOrder, refreshOrders, refreshingOrders, waterDialog?.kind]);

  async function reloadWork() {
    if (activeRefresh.current) return;
    const request = new AbortController();
    activeRefresh.current = request;
    setRefreshingOrders(true);
    try { await refreshOrders(request.signal); }
    finally {
      activeRefresh.current = undefined;
      if (!request.signal.aborted) setRefreshingOrders(false);
    }
  }
  const availableOfferings = new Map(offerings);
  const groups = new Map<string, Order[]>();
  for (const order of [...resource.data?.orders ?? [], ...more]) {
    if (deliveryUpdates && !order.delivery_change) continue;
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
      const applyStatus = (items: Order[]) => items.map(item => item.id === order.id ? { ...item, status: next } : item);
      resource.update(current => current && { ...current, orders: applyStatus(current.orders) });
      setPages(current => current.map(page => ({ ...page, orders: applyStatus(page.orders) })));
      setCompleting(undefined);
      await resource.invalidate([providerResources.orderStatistics(provider), ["provider", "orders", provider], ["provider", "water-delivery-day", provider]], false, false);
      await refreshOrders();
    }, "Status updated.", refresh, order.id);
  }
  function cancelDeliveryOrder() {
    if (!cancelling || cancelAction.working) return;
    const { order } = cancelling;
    void cancelAction.run(() => commerceAPI.cancelChangedDelivery(order.id), async () => {
      const applyCancellation = (items: Order[]) => items.map(item => item.id === order.id ? { ...item, status: "cancelled" } : item);
      resource.update(current => current && { ...current, orders: applyCancellation(current.orders) });
      setPages(current => current.map(page => ({ ...page, orders: applyCancellation(page.orders) })));
      setCancelling(undefined);
      await resource.invalidate([customerResources.orders], false, false);
      return resource.reconcile();
    }, "Order cancelled.", resource.retry);
  }
  const filtered = Boolean(filters.offering || (filters.status && filters.status !== "open"));
  const empty = resource.data && !updating && !orderError && groups.size === 0 && !cursor;
  return <section className="workspace-page" ref={pageHeading} tabIndex={-1}>
    {provider ? <h1 className="sr-only">Activity</h1> : <WorkspacePageHeading title={deliveryUpdates ? "Notifications" : "Activity"} />}
    {provider && !canFulfill && <p className="workspace-muted">You can view orders for this business.</p>}
    {provider && resource.data === null && !resource.error && <p className="workspace-muted">Orders are unavailable on this appliance.</p>}
    {provider && filters.run && <div className="workspace-actions">
      <p ref={runHeading} tabIndex={-1}>{filters.run.name} · {deliveryDateTime(filters.run, timeZone)}</p>
      <button type="button" className="button button--secondary" onClick={() => onFilter?.({ ...filters, run: undefined })}>Show all windows</button>
    </div>}
    {provider && (resource.data || filtered) && onFilter && <div className="provider-work__filters" role="group" aria-label="Order filters">
      <label className="workspace-field">Product or service<select className="workspace-input" value={filters.offering} onChange={event => onFilter({ ...filters, offering: event.target.value })}><option value="">All</option>{[...availableOfferings].map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
      <label className="workspace-field">Status<select className="workspace-input" value={filters.status} onChange={event => onFilter({ ...filters, status: event.target.value })}>
        {!openFilterUnavailable && <option value="open">Open orders</option>}<option value="">All statuses</option>{Object.entries(orderStatusLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
    </div>}
    <ResourceState {...resource} error={orderError} refreshing={resource.refreshing || refreshingOrders}
      retry={provider ? reloadWork : retry} label={provider ? "orders" : "activity"}
      empty={empty ? (provider ? (filtered ? "No orders match these filters." : "No orders yet.") : deliveryUpdates ? "No delivery updates yet." : "No activity yet.") : undefined} />
    {[...groups].map(([purchase, items]) => <section className="workspace-resource offering-menu-product order-receipt" key={purchase}>
      <header className="customer-order__header">
        <strong className="workspace-row__title">Order {purchase.slice(0, 8).toUpperCase()}</strong>
        <time dateTime={deliveryUpdates ? items[0].delivery_change?.changed_at : items[0].created_at}>
          {new Date((deliveryUpdates && items[0].delivery_change?.changed_at) || items[0].created_at)
            .toLocaleString(undefined, provider ? { dateStyle: "medium" } : { dateStyle: "medium", timeStyle: "short" })}
        </time>
      </header>
      {items.map(order => <details key={order.id}>
        <summary><span className="customer-order__summary">
          <strong className="workspace-row__title">{order.offering_name}</strong><span className="sr-only"> · </span>
          <StatusBadge status={order.status} label={orderStatusLabel(order.status)} />
        </span>{order.delivery_change && <p><strong>Delivery changed</strong></p>}
        {order.water_delivery && <p>Delivery {deliveryDateTime(order.water_delivery, timeZone)}</p>}
        {order.delivery_change && !order.water_delivery && Object.hasOwn(nextStatuses, order.status) && <p>Waiting for the next available window.</p>}
        {order.delivered_total_minor !== undefined && <>{" "}<DeliveryQuantity lines={order.lines} /></>}</summary>
        <div className="customer-order__details">
          {provider && order.fulfillment_details && <p>{order.fulfillment_details}</p>}
          {!provider && order.provider_name && <p className="customer-order__provider">{order.provider_name}</p>}
          {order.delivery_change && <p>Previous delivery {deliveryDateTime(order.delivery_change.previous, timeZone)}</p>}
          {!provider && order.delivery_change && ["submitted", "acknowledged", "accepted"].includes(order.status) &&
            <button type="button" className="button button--secondary" disabled={cancelAction.working || !!resource.error}
              onClick={event => { cancelAction.clearFeedback(); setCancelling({ order, opener: event.currentTarget }); }}>Cancel order</button>}
          <ul className="offering-menu-list">{order.lines.map(line => <li className="offering-menu-row" key={line.line_number}><span>
            {line.delivered_quantity === undefined ? `${line.quantity} × ${line.offering_name}`
              : <>{line.offering_name}
                {line.ordered_quantity !== undefined && line.ordered_quantity !== line.delivered_quantity && ` · ${line.ordered_quantity} ordered`}
                {` · ${line.delivered_quantity} delivered`}
              </>}
            {order.offering_slug === "water-can" && ` · ${money(line.unit_price_minor, order.currency)} per can`}
          </span>{money(line.delivered_quantity === undefined ? line.line_total_minor : line.delivered_quantity * line.unit_price_minor, order.currency)}</li>)}</ul>
          <div className="offering-menu-row">
            {order.delivered_total_minor !== undefined ? <span>Delivery charge</span> : !provider && <span>Total</span>}
            <strong>{money(order.delivered_total_minor ?? order.total_minor, order.currency)}</strong>
            {provider && canFulfill && completing !== order.id && Object.hasOwn(nextStatuses, order.status) && <div className="workspace-actions">{nextStatuses[order.status].map(next => (
              <button className={`button button--${next === "accepted" || next === "fulfilled" ? "primary" : "secondary"}`}
                key={next} type="button" disabled={updating || !!orderError}
                onClick={() => next === "fulfilled" && order.offering_slug === "water-can" ? setCompleting(order.id) : changeStatus(order, next)}>{nextLabels[next]}</button>
            ))}</div>}
          </div>
          {provider && completing === order.id && order.status === "accepted" && <WaterDeliveryForm key={order.id} order={order}
            saving={updating || !!orderError} onCancel={() => setCompleting(undefined)}
            onConfirm={lines => changeStatus(order, "fulfilled", lines)} />}
          {provider && <ActionFeedback working={action.workingFor(order.id)} error={action.feedbackFor(order.id).error}
            workingLabel="Updating order…" />}
          {provider && order.feedback && <FeedbackDetails feedback={order.feedback} />}
          {provider && order.offering_slug === "water-can" && <div className="workspace-actions">
            <button type="button" className="button button--secondary" disabled={action.working || !!resource.error}
              onClick={event => setWaterDialog({ kind: "khata", orderID: order.id, opener: event.currentTarget })}>Customer khata</button>
            {canManage && Object.hasOwn(nextStatuses, order.status) &&
              <button type="button" className="button button--secondary" aria-disabled={updating || !!orderError || undefined}
                onClick={event => {
                  if (!updating && !orderError) setWaterDialog({ kind: "adjustment", orderID: order.id, opener: event.currentTarget });
                }}>Customer adjustment</button>}
          </div>}
          {!provider && order.status === "fulfilled" && <CustomerFeedback key={order.id} order={order}
            readPending={resource.refreshing || !!resource.error} onSaved={async feedback => {
            if (feedback) {
              const applyFeedback = (items: Order[]) => items.map(item => item.id === order.id ? { ...item, feedback } : item);
              resource.update(current => current && { ...current, orders: applyFeedback(current.orders) });
              setPages(current => current.map(page => ({ ...page, orders: applyFeedback(page.orders) })));
            }
            await resource.invalidate([customerResources.orders], false, false);
            if (!feedback && pages.length) return refreshOrders();
            return resource.reconcile();
          }} />}
        </div>
      </details>)}
    </section>)}
    {cursor && <button className="button button--secondary" type="button" disabled={action.working || refreshingOrders} onClick={() => void action.run(() => loadMore(cursor), page => { setPages(current => [...current, page]); }, "")}>More orders</button>}
    <ActionFeedback {...action.feedbackFor("form")} working={action.workingFor("form")} workingLabel="Loading more orders…" />
    <ActionFeedback message={action.message} announceSuccessOnly />
    {!cancelling && <ActionFeedback {...cancelAction} resourceReportsRefresh announceSuccessOnly />}
    {cancelling && <WorkspaceDialog title="Cancel this order?" opener={cancelling.opener} fallbackFocus={pageHeading}
      busy={cancelAction.working} onDismiss={() => setCancelling(undefined)}
      actions={<>
        <button className="button button--secondary" type="button" disabled={cancelAction.working} onClick={() => setCancelling(undefined)}>Keep order</button>
        <button className="button button--primary" type="button" disabled={cancelAction.working} onClick={cancelDeliveryOrder}>Cancel order</button>
      </>}><ActionFeedback {...cancelAction} workingLabel="Cancelling order…" /></WorkspaceDialog>}
    {provider && waterDialog?.kind === "khata" && <WaterKhata provider={provider} orderID={waterDialog.orderID} canRecord={canManage}
      opener={waterDialog.opener} onClose={() => setWaterDialog(undefined)} />}
    {provider && canManage && waterDialog?.kind === "adjustment" &&
      <WaterOrderAdjustment provider={provider} orderID={waterDialog.orderID} opener={waterDialog.opener}
        onClose={() => setWaterDialog(undefined)} onSaved={() => {
          setWaterDialog(undefined);
          void reloadWork();
        }} />}
  </section>;
}

function DeliveryQuantity({ lines }: { lines: Order["lines"] }) {
  const cans = lines.reduce((total, line) => total + (line.delivered_quantity ?? line.quantity), 0);
  return <span className="customer-order__delivery-count workspace-muted">{cans} {cans === 1 ? "can" : "cans"} delivered</span>;
}

function WaterDeliveryForm({ order, saving, onCancel, onConfirm }: {
  order: Order; saving: boolean; onCancel: () => void; onConfirm: (lines: DeliveredLine[]) => void;
}) {
  const [problem, setProblem] = useState("");
  const [edits, setEdits] = useState<Record<number, string>>({});
  const fields = order.lines.map(line => ({
    line, value: edits[line.line_number] ?? String(line.quantity)
  }));
  const counts = fields.map(({ line, value }) => ({
    line_number: line.line_number, quantity: value === "" ? NaN : Number(value)
  }));
  const complete = counts.every(({ quantity }) => Number.isInteger(quantity) && quantity >= 0 && quantity <= maxWaterDeliveryQuantity);
  const amount = counts.reduce((total, line, index) => total + line.quantity * order.lines[index].unit_price_minor, 0);
  return <form className="order-feedback" onSubmit={event => {
    event.preventDefault();
    if (saving || !complete) return;
    if (!counts.some(line => line.quantity > 0)) {
      setProblem("Enter at least one delivered can.");
      return;
    }
    setProblem("");
    onConfirm(counts);
  }}>
    <p>Adjust the quantities if needed. Enter 0 for any undelivered item.</p>
    {fields.map(({ line, value }) => <label className="workspace-field" key={line.line_number}>
      {line.offering_name} ({line.quantity} ordered)
      <input className="workspace-input" name={String(line.line_number)} type="number" min="0" max={maxWaterDeliveryQuantity} step="1"
        required disabled={saving} value={value} onChange={event => {
          const entered = event.currentTarget.value;
          setEdits(current => ({ ...current, [line.line_number]: entered }));
          setProblem("");
        }} />
    </label>)}
    {complete && Number.isSafeInteger(amount) && <output>Final charge <strong>{money(amount, order.currency)}</strong></output>}
    {problem && <p role="alert">{problem}</p>}
    <div className="workspace-actions">
      <button type="submit" className="button button--primary" disabled={saving}>Confirm delivery</button>
      <button type="button" className="button button--secondary" disabled={saving} onClick={onCancel}>Cancel</button>
    </div>
  </form>;
}

function FeedbackDetails({ feedback, title = "Customer feedback", summaryRef }: {
  feedback: Order["feedback"]; title?: string; summaryRef?: React.Ref<HTMLElement>;
}) {
  return <div className="order-feedback__saved">
    <strong ref={summaryRef} tabIndex={summaryRef ? -1 : undefined}>{title}</strong>
    {feedback?.rating && <span>{feedback.rating} / 5</span>}
    {feedback?.not_served && <span>Order not served</span>}
    {feedback?.comment && <p>{feedback.comment}</p>}
  </div>;
}

function CustomerFeedback({ order, readPending, onSaved }: {
  order: Order;
  readPending: boolean;
  onSaved: (feedback: Order["feedback"]) => Promise<unknown>;
}) {
  const [editing, setEditing] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const submitted = confirmed || !!order.feedback;
  const giveFeedbackButton = useRef<HTMLButtonElement>(null);
  const submittedSummary = useRef<HTMLElement>(null);
  const restoreFocus = useRef(false);
  useEffect(() => {
    if (!editing && restoreFocus.current) {
      restoreFocus.current = false;
      (submitted ? submittedSummary : giveFeedbackButton).current?.focus();
    }
  }, [editing, submitted]);
  const [rating, setRating] = useState("");
  const [notServed, setNotServed] = useState(false);
  const [comment, setComment] = useState("");
  const action = useAction();
  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitted || readPending || action.working) return;
    const feedback = { ...(rating ? { rating: Number(rating) } : {}), not_served: notServed, comment: comment.trim() };
    void action.run(async () => {
      try {
        await commerceAPI.saveFeedback({ order_id: order.id, ...feedback });
        return feedback;
      } catch (error) {
        if (error instanceof ApiError && error.status === 409 && error.code === "feedback_already_submitted") return undefined;
        throw error;
      }
    }, saved => {
      restoreFocus.current = true;
      setConfirmed(true);
      setEditing(false);
      return onSaved(saved);
    }, saved => saved ? "Feedback saved." : "Feedback already submitted.");
  }
  return <div className="order-feedback">
    {submitted && <FeedbackDetails feedback={order.feedback} title="Feedback submitted" summaryRef={submittedSummary} />}
    {!submitted && !editing && <button ref={giveFeedbackButton} type="button" className="button button--secondary" aria-disabled={readPending || undefined} onClick={() => {
      if (readPending) return;
      setRating("");
      setNotServed(false);
      setComment("");
      action.clearFeedback();
      setEditing(true);
    }}>Give feedback</button>}
    {!submitted && editing && <form className="workspace-form" onSubmit={submit}>
      <p className="workspace-muted">You can send feedback once per order.</p>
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
        <button type="button" className="button button--secondary" disabled={action.working} onClick={() => { restoreFocus.current = true; setEditing(false); }}>Cancel</button></div>
    </form>}
    <ActionFeedback {...action} resourceReportsRefresh announceSuccessOnly />
  </div>;
}
