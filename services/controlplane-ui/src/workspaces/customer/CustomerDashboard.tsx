import { DashboardServices, DashboardSummary } from "../../offerings/DashboardCards";
import { DashboardPromotions, type DashboardPromotion } from "../../offerings/DashboardPromotions";
import { workspaceApps } from "../../offerings/MiniAppLinks";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useCustomerPurchases } from "./useCustomerPurchases";

const memberPromotions: readonly DashboardPromotion[] = [
  { id: "zonities", title: "Explore Zonities", href: "/app/memberships", image: "/login-neighborhood-optimized.jpg" },
  { id: "local-services", title: "Services near you", href: "/app/offerings" }
];

export function CustomerDashboard() {
  const activity = useCustomerPurchases();
  const summary = activity.data?.summary;
  const tiles = workspaceApps("customer").map(app => ({ ...app, documentLink: true }));
  return <section className="workspace-page dashboard">
    <h1 className="sr-only">Dashboard</h1>
    {summary && summary.in_progress > 0 && <DashboardSummary title="Activity" href="/app/activity" metrics={[
      { label: "In progress", value: summary.in_progress }, { label: "Completed", value: summary.completed }
    ]} />}
    <DashboardPromotions promotions={memberPromotions} />
    <DashboardServices tiles={tiles} />
    <ResourceState {...activity} label="order summary" quiet />
    {!activity.error && (activity.data === null || (activity.data && !summary)) && <p className="workspace-muted">Order summary is unavailable.</p>}
  </section>;
}
