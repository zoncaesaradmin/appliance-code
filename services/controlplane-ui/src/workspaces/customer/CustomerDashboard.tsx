import { offeringModules } from "../../offerings/registry";
import { MiniAppLinks } from "../../offerings/MiniAppLinks";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { OfferingMetrics } from "../../offerings/ProviderStatistics";
import { useCustomerPurchases } from "./useCustomerPurchases";
import "./dashboard.css";

export function CustomerDashboard() {
  const activity = useCustomerPurchases();
  const summary = activity.data?.summary;
  return <section className="workspace-page customer-dashboard">
    <h1 className="sr-only">Dashboard</h1>
    {offeringModules.customerDashboard().map(({ slug, Component }) => <Component key={slug} />)}
    <MiniAppLinks audience="customer" />
    <ResourceState {...activity} label="order summary" />
    {summary && !activity.error && <ResourceLink className="workspace-resource customer-dashboard__orders" href="/app/activity" aria-label="View order activity">
      <div className="customer-dashboard__heading"><h2>Orders</h2><span aria-hidden="true">›</span></div>
      <OfferingMetrics metrics={[
        { id: "total", label: "Total", value: summary.total },
        { id: "progress", label: "In progress", value: summary.in_progress },
        { id: "completed", label: "Completed", value: summary.completed }
      ]} />
    </ResourceLink>}
    {!activity.error && (activity.data === null || (activity.data && !summary)) && <p className="workspace-muted">Order summary is unavailable.</p>}
  </section>;
}
