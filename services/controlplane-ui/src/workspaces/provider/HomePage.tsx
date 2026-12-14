import { offeringModules } from "../../offerings/registry";
import { MiniAppLinks } from "../../offerings/MiniAppLinks";
import type { CatalogOffering, ProviderOrderStatistics } from "./api/types";
import { OfferingMetrics } from "../../offerings/ProviderStatistics";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "./components";
import { ProviderModuleStatistics, providerModuleDashboard } from "./OfferingStatisticsPage";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";

export function ProviderHomePage({ providerID }: { providerID: string }) {
  const { catalog } = useProviderOfferings(providerID);
  const visible = catalog.data?.filter(offering => {
    const entry = offeringModules.providerHomeLink(offering.slug);
    if (entry && !offering.runnable) return false;
    return hasEnabledParticipation(offering) || (offering.participation?.status === "approved" && entry?.keepAfterDisable);
  });
  return (
    <section className="workspace-page">
      <h1 className="sr-only">Dashboard</h1>
      <MiniAppLinks audience="provider" />
      <ResourceState {...catalog} label="offerings"
        empty={visible?.length === 0 ? "No offerings are enabled for this provider yet." : undefined} />
      {!!visible?.length && !catalog.error && <OfferingCards providerID={providerID} offerings={visible} />}
    </section>
  );
}

type OfferingCardsProps = { providerID: string; offerings: CatalogOffering[] };

function OfferingCards(props: OfferingCardsProps) {
  const needsOrderStatistics = props.offerings.some(offering =>
    !offeringModules.providerHomeLink(offering.slug) && !providerModuleDashboard(offering));
  return needsOrderStatistics ? <OfferingCardsWithOrderStatistics {...props} /> : <OfferingCardList {...props} />;
}

function OfferingCardsWithOrderStatistics(props: OfferingCardsProps) {
  const resource = useProviderOrderStatistics(props.providerID);
  return <>
    <ResourceState {...resource} label="order statistics" />
    <OfferingCardList {...props} report={resource.data} />
  </>;
}

function OfferingCardList({ providerID, offerings, report }: OfferingCardsProps & { report?: ProviderOrderStatistics }) {
  const bySlug = new Map(report?.offerings.map((row) => [row.catalog_slug, row]));
  return (
    <ul className="provider-grid">
      {offerings.map((offering) => {
        const dashboard = providerModuleDashboard(offering);
        const entry = offeringModules.providerHomeLink(offering.slug);
        const availability = offering.participation?.suspended ? "Suspended"
          : !offering.enabled ? "Unavailable"
          : !hasEnabledParticipation(offering) ? "Disabled" : undefined;
        return (
          <li className="workspace-resource provider-offering-card" key={offering.slug}>
            <div className="provider-offering-card__heading">
              <h2>
                <ResourceLink className="provider-offering-card__link" aria-label={entry ? `${offering.name} · ${entry.label}` : `${offering.name} statistics`} href={entry ? `/provider/offerings/${offering.slug}` : `/provider/dashboard/${offering.slug}`}>
                  {offering.name}
                </ResourceLink>
              </h2>
              <span className={availability ? "provider-offering-state provider-offering-state--limited" : "provider-offering-state"}>
                {availability || <span className="sr-only">Enabled</span>}
              </span>
            </div>
            {!entry && (dashboard
              ? <ProviderModuleStatistics dashboard={dashboard} providerID={providerID} offeringSlug={offering.slug} />
              : report?.commerce_enabled
                ? <OfferingMetrics metrics={orderStatistics(bySlug.get(offering.slug)).summary} />
                : report && <span className="workspace-muted">Order reporting unavailable</span>)}
          </li>
        );
      })}
    </ul>
  );
}
