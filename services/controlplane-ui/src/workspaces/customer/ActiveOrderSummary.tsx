import { ResourceLink } from "../../platform/ResourceLink";
import { orderStatusLabel } from "../commerce/orderStatus";
import { useCustomerPurchases } from "./useCustomerPurchases";

export function ActiveOrderSummary({ zone }: { zone: string }) {
  const activity = useCustomerPurchases();
  if (activity.error) return null;

  // Activity is paginated and account-wide. Only summarize a confirmed active
  // record from this locality. A first page without a match proves nothing.
  const order = activity.data?.orders?.find(item => item.geo_zone_id === zone &&
    ["submitted", "acknowledged", "accepted"].includes(item.status));
  if (!order) return null;

  return <aside className="customer-active-order" aria-labelledby="customer-active-order-heading">
    <h2 id="customer-active-order-heading">Active order</h2>
    <div className="customer-active-order__body">
      <p><strong>{order.offering_name}</strong><br /><span className="workspace-muted">{orderStatusLabel(order.status)}</span></p>
      <ResourceLink className="workspace-inline-link" href="/app/activity">View activity</ResourceLink>
    </div>
  </aside>;
}
