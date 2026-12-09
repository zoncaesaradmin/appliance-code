import type { CatalogOffering } from "./api/types";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";
import { providerResources } from "./resources";
import { offeringModules } from "../../offerings/registry";
import {
  OfferingMetrics,
  OfferingStatisticsDetail,
  type ProviderOfferingDashboard
} from "../../offerings/ProviderStatistics";
import { useResource } from "../../platform/useResource";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { ResourceLink } from "../../platform/ResourceLink";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";

export function OfferingStatisticsPage(props: { providerID: string; slug: string }) {
  const { catalog } = useProviderOfferings(props.providerID);
  const offering = catalog.error ? undefined : catalog.data?.find((item) =>
    item.slug === props.slug && hasEnabledParticipation(item)
  );
  const dashboard = offering && providerModuleDashboard(offering);

  return (
    <section className="mobile-workspace__page">
      <div><ResourceLink href="/provider">Back to dashboard</ResourceLink></div>
      <h1>{offering ? `${offering.name} statistics` : "Offering statistics"}</h1>
      <ResourceState {...catalog} label="offerings" />
      {offering && (dashboard
        ? <ProviderModuleStatistics offeringSlug={offering.slug} providerID={props.providerID} dashboard={dashboard} detail />
        : <OrderStatisticsDetail offeringSlug={offering.slug} providerID={props.providerID} />)}
      {!offering && catalog.data && !catalog.error && <p>This offering isn’t enabled for the selected provider.</p>}
    </section>
  );
}

export function providerModuleDashboard(offering: CatalogOffering) {
  return offering.runnable && offering.authorized_actions.includes("open")
    ? offeringModules.providerDashboard(offering.slug)
    : undefined;
}

function OrderStatisticsDetail({ offeringSlug, providerID }: { offeringSlug: string; providerID: string }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const row = report?.offerings.find((item) => item.catalog_slug === offeringSlug);
  return (
    <>
      <ResourceState {...resource} label="order statistics" />
      {report && (report.commerce_enabled
        ? <OfferingStatisticsDetail statistics={orderStatistics(row, report.reporting_time_zone)} />
        : <p>Order reporting is unavailable on this appliance.</p>)}
    </>
  );
}

export function ProviderModuleStatistics(props: {
  providerID: string;
  offeringSlug: string;
  dashboard: ProviderOfferingDashboard;
  detail?: boolean;
}) {
  const { providerID, offeringSlug, dashboard, detail } = props;
  const resource = useResource((signal) => dashboard.loadStatistics(providerID, signal), {
    key: providerResources.statistics(providerID, offeringSlug)
  });
  const Summary = dashboard.Summary;
  const Detail = dashboard.Detail;

  return (
    <>
      <ResourceState {...resource} label="offering statistics" />
      {resource.data && !resource.error && (detail
        ? (Detail ? <Detail statistics={resource.data} /> : <OfferingStatisticsDetail statistics={resource.data} />)
        : (Summary ? <Summary statistics={resource.data} /> : <OfferingMetrics metrics={resource.data.summary} />))}
    </>
  );
}
