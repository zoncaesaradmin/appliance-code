import { DashboardServices, DashboardSummary, type ServiceTile } from "../../offerings/DashboardCards";
import { workspaceApps } from "../../offerings/MiniAppLinks";
import { ResourceState } from "./components";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { isEnabledProviderOffering, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID, active }: { providerID: string; active: boolean }) {
  const { catalog } = useProviderOfferings(providerID);
  const visible = catalog.error ? undefined : catalog.data?.filter(isEnabledProviderOffering);
  const apps = new Map(workspaceApps("provider", providerID).map(app => [app.id, app]));
  const scope = new URLSearchParams({ provider_id: providerID });
  const statistics = new Set<string>();
  const tiles: ServiceTile[] = (visible ?? []).map(offering => {
    const app = apps.get(offering.slug);
    const report = `/provider/dashboard/${offering.slug}?${scope}`;
    if (offering.menu_enabled || !app) statistics.add(offering.slug);
    return {
      id: offering.slug,
      title: app?.title ?? offering.name,
      path: app?.path ?? report,
      documentLink: !!app,
      statisticsPath: app && offering.menu_enabled ? report : undefined
    };
  });
  return (
    <section className="workspace-page dashboard">
      <h1 className="sr-only">Dashboard</h1>
      {active && statistics.size > 0 && <ProviderWorkSummary providerID={providerID} slugs={statistics} />}
      <DashboardServices key={providerID} tiles={tiles} />
      <ResourceState {...catalog} label="products and services"
        empty={visible?.length === 0 ? "No products or services are enabled yet." : undefined} />
    </section>
  );
}

function ProviderWorkSummary({ providerID, slugs }: { providerID: string; slugs: ReadonlySet<string> }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const totals = { pending: 0, today: 0, fulfilled: 0 };
  if (report?.commerce_enabled) {
    for (const row of report.offerings) {
      if (!slugs.has(row.catalog_slug)) continue;
      for (const metric of orderStatistics(row).summary) {
        if (metric.id === "pending" || metric.id === "today" || metric.id === "fulfilled") totals[metric.id] += metric.value;
      }
    }
  }
  return <>
    {report?.commerce_enabled && <DashboardSummary title="Work"
      href={`/provider/work?${new URLSearchParams({ provider_id: providerID })}`}
      metrics={[
        { label: "Pending", value: totals.pending },
        { label: "New today", value: totals.today },
        { label: "Completed", value: totals.fulfilled }
      ]} />}
    <ResourceState {...resource} label="order statistics" quiet />
    {report && !report.commerce_enabled && <p className="workspace-muted">Order reporting unavailable</p>}
  </>;
}
