import { MiniAppLinks, workspaceApps } from "../../offerings/MiniAppLinks";
import type { CatalogOffering } from "./api/types";
import { OfferingMetrics } from "../../offerings/ProviderStatistics";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "./components";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { isEnabledProviderOffering, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID }: { providerID: string }) {
  const { catalog } = useProviderOfferings(providerID);
  const visible = catalog.error ? undefined : catalog.data?.filter(isEnabledProviderOffering);
  const enabledSlugs = new Set(visible?.map(offering => offering.slug));
  const links = workspaceApps("provider", providerID).filter(app => enabledSlugs.has(app.id));
  const standalone = new Set(links.map(app => app.id));
  const statistics = visible?.filter(offering => offering.menu_enabled || !standalone.has(offering.slug));
  return (
    <section className="workspace-page">
      <h1 className="sr-only">Dashboard</h1>
      <MiniAppLinks links={links} />
      <ResourceState {...catalog} label="offerings"
        empty={visible?.length === 0 ? "No offerings are enabled for this provider yet." : undefined} />
      {!!statistics?.length && <OfferingCards providerID={providerID} offerings={statistics} />}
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
        {offerings.map((offering) => (
          <li className="workspace-resource provider-offering-card" key={offering.slug}>
            <div className="provider-offering-card__heading">
              <h2>
                <ResourceLink className="provider-offering-card__link" aria-label={`${offering.name} statistics`} href={`/provider/dashboard/${offering.slug}`}>
                  {offering.name}
                </ResourceLink>
              </h2>
              <span className="provider-offering-state"><span className="sr-only">Enabled</span></span>
            </div>
            {report?.commerce_enabled
              ? <OfferingMetrics metrics={orderStatistics(bySlug.get(offering.slug)).summary} />
              : report && <span className="workspace-muted">Order reporting unavailable</span>}
          </li>
        ))}
      </ul>
    </>
  );
}
