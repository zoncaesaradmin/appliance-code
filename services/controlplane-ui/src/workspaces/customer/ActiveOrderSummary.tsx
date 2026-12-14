import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { useResource } from "../../platform/useResource";
import { commerceAPI, type Order } from "../commerce/api";
import { orderStatusLabel } from "../commerce/orderStatus";
import { customerResources } from "./resources";
import { useCustomerPurchases } from "./useCustomerPurchases";

const activeStatuses = new Set(["submitted", "acknowledged", "accepted"]);

function findActiveOrder(orders: Order[], zone: string) {
  return orders.find(order => order.geo_zone_id === zone && activeStatuses.has(order.status));
}

export function ActiveOrderSummary({ zone, account }: { zone: string; account?: string }) {
  const activity = useCustomerPurchases();
  if (activity.error) return null;

  const page = activity.data;
  const order = page && findActiveOrder(page.orders, zone);
  if (order) return <OrderCard order={order} />;
  if (!page?.next_cursor || page.summary?.in_progress === 0) return null;

  return <OlderActiveOrder zone={zone} account={account} firstCursor={page.next_cursor} />;
}

function OlderActiveOrder({ zone, account, firstCursor }: { zone: string; account?: string; firstCursor: string }) {
  const lookup = useResource(async signal => {
    const seen = new Set<string>();
    let cursor: string | undefined = firstCursor;
    while (cursor) {
      signal.throwIfAborted();
      if (seen.has(cursor)) throw new Error("Activity returned a repeated page. Try again.");
      seen.add(cursor);
      const page = await commerceAPI.activity(cursor, signal);
      const order = findActiveOrder(page.orders, zone);
      if (order) return order;
      cursor = page.next_cursor;
    }
    return null;
  }, { key: [...customerResources.orders, "active", account ?? "", zone, firstCursor], staleTime: 10_000 });

  return <>
    <ResourceState {...lookup} label="active order" quiet />
    {!lookup.error && lookup.data && <OrderCard order={lookup.data} />}
  </>;
}

function OrderCard({ order }: { order: Order }) {
  return <aside className="workspace-resource customer-active-order" aria-labelledby="customer-active-order-heading">
    <h2 id="customer-active-order-heading">Active order</h2>
    <div className="customer-active-order__body">
      <div className="customer-active-order__record">
        <strong className="workspace-row__title">{order.offering_name}</strong>
        <StatusBadge status={order.status} label={orderStatusLabel(order.status)} />
      </div>
      <ResourceLink className="workspace-inline-link" href="/app/activity">View activity</ResourceLink>
    </div>
  </aside>;
}
