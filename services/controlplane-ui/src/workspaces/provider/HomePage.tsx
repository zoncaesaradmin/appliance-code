import type { CatalogOffering } from "./api/types";
import { EmptyState } from "../../components";
import { OfferingMetrics } from "../../offerings/ProviderStatistics";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "./components";
import { ProviderModuleStatistics, providerModuleDashboard } from "./OfferingStatisticsPage";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID, canEditMenu }: { providerID: string; canEditMenu?: boolean }) {
  const { catalog } = useProviderOfferings(providerID);
  const enabled = catalog.data?.filter(hasEnabledParticipation);
  return (
    <section className="mobile-workspace__page provider-workspace">
      <h1 className="sr-only">Dashboard</h1>
      <ResourceState {...catalog} label="offerings" />
      {enabled && !catalog.error && (enabled.length
        ? <OfferingCards providerID={providerID} offerings={enabled} canEditMenu={canEditMenu} />
        : <EmptyState message="No offerings are enabled for this provider yet." />)}
    </section>
  );
}

function OfferingCards({ providerID, offerings, canEditMenu }: { providerID: string; offerings: CatalogOffering[]; canEditMenu?: boolean }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const bySlug = new Map(report?.offerings.map((row) => [row.catalog_slug, row]));

  return (
    <>
      <ResourceState {...resource} label="order statistics" />
      <ul className="provider-grid">
        {offerings.map((offering) => {
          const dashboard = providerModuleDashboard(offering);
          const availability = offering.participation?.suspended ? "Suspended" : offering.enabled ? undefined : "Unavailable";
          return (
            <li className="workspace-resource provider-offering-card" key={offering.slug}>
              <div className="provider-offering-card__heading">
                <h2>
                  <ResourceLink className="provider-offering-card__link" aria-label={`${offering.name} statistics`} href={`/provider/dashboard/${offering.slug}`}>
                    {offering.name}
                  </ResourceLink>
                </h2>
                <span className={availability ? "provider-offering-state provider-offering-state--limited" : "provider-offering-state"}>
                  {availability || <span className="sr-only">Enabled</span>}
                </span>
              </div>
              {dashboard
                ? <ProviderModuleStatistics dashboard={dashboard} providerID={providerID} offeringSlug={offering.slug} />
                : report?.commerce_enabled
                  ? <OfferingMetrics metrics={orderStatistics(bySlug.get(offering.slug)).summary} />
                  : report && <span className="workspace-muted">Order reporting unavailable</span>}
              {canEditMenu && offering.menu_enabled && !availability && report?.commerce_enabled && <ResourceLink className="button button--secondary" aria-label={`${offering.name} offering menu`} href={`/provider/dashboard/${offering.slug}/menu`}>Offering menu</ResourceLink>}
            </li>
          );
        })}
      </ul>
    </>
  );
}
