import { DashboardServices, DashboardSummary, type ServiceTile } from "../../offerings/DashboardCards";
import { workspaceApps } from "../../offerings/MiniAppLinks";
import { ResourceState } from "./components";
import { useProviderOrderStatistics } from "./orderStatistics";
import { providerActivityRoute } from "./routes";
import { isEnabledProviderOffering, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID, active }: { providerID: string; active: boolean }) {
  const { catalog } = useProviderOfferings(providerID);
  const visible = catalog.error ? undefined : catalog.data?.filter(isEnabledProviderOffering);
  const apps = new Map(workspaceApps("provider", providerID).map(app => [app.id, app]));
  const activitySlugs = new Set<string>();
  const tiles: ServiceTile[] = (visible ?? []).map(offering => {
    const app = apps.get(offering.slug);
    if (offering.menu_enabled || !app) activitySlugs.add(offering.slug);
    return {
      id: offering.slug,
      title: app?.title ?? offering.name,
      path: app?.path ?? `${providerActivityRoute}?${new URLSearchParams({ provider_id: providerID, offering: offering.slug })}`,
      documentLink: !!app
    };
  });
  return (
    <section className="workspace-page dashboard">
      <h1 className="sr-only">Dashboard</h1>
      {active && activitySlugs.size > 0 && <ProviderActivitySummary providerID={providerID} slugs={activitySlugs} />}
      <DashboardServices key={providerID} tiles={tiles} />
      <ResourceState {...catalog} label="products and services"
        empty={visible?.length === 0 ? "No products or services are enabled yet." : undefined} />
    </section>
  );
}

function ProviderActivitySummary({ providerID, slugs }: { providerID: string; slugs: ReadonlySet<string> }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const totals = { pending: 0, today: 0, fulfilled: 0 };
  if (report?.commerce_enabled) {
    for (const row of report.offerings) {
      if (!slugs.has(row.catalog_slug)) continue;
      const counts = row.by_status;
      totals.pending += (counts?.submitted ?? 0) + (counts?.acknowledged ?? 0) + (counts?.accepted ?? 0);
      totals.today += row.received_today ?? 0;
      totals.fulfilled += counts?.fulfilled ?? 0;
    }
  }
  return <>
    {report?.commerce_enabled && <DashboardSummary
      href={`${providerActivityRoute}?${new URLSearchParams({ provider_id: providerID })}`}
      metrics={[
        { label: "Pending", value: totals.pending },
        { label: "New today", value: totals.today },
        { label: "Completed", value: totals.fulfilled }
      ]} />}
    <ResourceState {...resource} label="order statistics" quiet />
    {report && !report.commerce_enabled && <p className="workspace-muted">Order reporting unavailable</p>}
  </>;
}
