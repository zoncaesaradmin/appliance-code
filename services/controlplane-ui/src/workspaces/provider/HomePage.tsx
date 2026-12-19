import { MiniAppLinks } from "../../offerings/MiniAppLinks";
import type { CatalogOffering } from "./api/types";
import { OfferingMetrics } from "../../offerings/ProviderStatistics";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "./components";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID }: { providerID: string }) {
  const { catalog } = useProviderOfferings(providerID);
  const visible = catalog.data?.filter(hasEnabledParticipation);
  return (
    <section className="workspace-page">
      <h1 className="sr-only">Dashboard</h1>
      <MiniAppLinks audience="provider" providerID={providerID} />
      <ResourceState {...catalog} label="offerings"
        empty={visible?.length === 0 ? "No offerings are enabled for this provider yet." : undefined} />
      {!!visible?.length && !catalog.error && <OfferingCards providerID={providerID} offerings={visible} />}
    </section>
  );
}

function OfferingCards({ providerID, offerings }: { providerID: string; offerings: CatalogOffering[] }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const bySlug = new Map(report?.offerings.map((row) => [row.catalog_slug, row]));
  return (
    <>
      <ResourceState {...resource} label="order statistics" />
      <ul className="provider-grid">
        {offerings.map((offering) => {
          const availability = offering.participation?.suspended ? "Suspended" : !offering.enabled ? "Unavailable" : undefined;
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
              {report?.commerce_enabled
                ? <OfferingMetrics metrics={orderStatistics(bySlug.get(offering.slug)).summary} />
                : report && <span className="workspace-muted">Order reporting unavailable</span>}
            </li>
          );
        })}
      </ul>
    </>
  );
}
