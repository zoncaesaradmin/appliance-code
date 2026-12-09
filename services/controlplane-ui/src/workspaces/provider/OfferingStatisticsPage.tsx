import type { CatalogOffering } from "./api/types";
import { useProviderOfferings } from "./useOfferings";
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

export function OfferingStatisticsPage(props: { providerID: string; slug: string }) {
  const { catalog } = useProviderOfferings(props.providerID);
  const offering = catalog.error ? undefined : catalog.data?.find((item) =>
    item.slug === props.slug && item.participation?.status === "approved" && item.participation.enabled
  );

  return (
    <section className="mobile-workspace__page">
      <div><ResourceLink href="/provider">Back to dashboard</ResourceLink></div>
      <h1>{offering ? `${offering.name} statistics` : "Offering statistics"}</h1>
      <ResourceState {...catalog} label="offerings" />
      {offering && <ProviderStatistics offering={offering} providerID={props.providerID} detail />}
      {!offering && catalog.data && !catalog.error && <p>This offering isn’t enabled for the selected provider.</p>}
    </section>
  );
}

export function ProviderStatistics(props: { offering: CatalogOffering; providerID: string; detail?: boolean }) {
  const { offering, ...view } = props;
  const dashboard = offering.runnable && offering.authorized_actions.includes("open")
    ? offeringModules.providerDashboard(offering.slug)
    : undefined;

  if (!dashboard) return view.detail ? <p>Statistics aren’t available for this offering yet.</p> : null;
  return <ProviderStatisticsResource {...view} offeringSlug={offering.slug} dashboard={dashboard} />;
}

function ProviderStatisticsResource(props: {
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
