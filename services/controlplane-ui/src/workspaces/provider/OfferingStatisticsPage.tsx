import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";
import { OfferingStatisticsDetail } from "../../offerings/ProviderStatistics";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceBack } from "../../platform/components/WorkspaceBack";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { orderStatistics, useProviderOrderStatistics } from "./orderStatistics";
import { providerWorkspaceBack } from "./routes";

export function OfferingStatisticsPage(props: { providerID: string; slug: string }) {
  const { catalog } = useProviderOfferings(props.providerID);
  const offering = catalog.error ? undefined : catalog.data?.find((item) =>
    item.slug === props.slug && hasEnabledParticipation(item)
  );

  return (
    <section className="workspace-page">
      <WorkspacePageHeading title={offering ? `${offering.name} statistics` : "Offering statistics"}
        back={<WorkspaceBack spa {...providerWorkspaceBack(props.providerID, "/provider", "Back to dashboard")} />} />
      <ResourceState {...catalog} label="offerings" />
      {offering && <OrderStatisticsDetail offeringSlug={offering.slug} providerID={props.providerID} />}
      {!offering && catalog.data && !catalog.error && <p>This offering isn’t enabled for the selected provider.</p>}
    </section>
  );
}

function OrderStatisticsDetail({ offeringSlug, providerID }: { offeringSlug: string; providerID: string }) {
  const resource = useProviderOrderStatistics(providerID);
  const report = resource.data;
  const row = report?.offerings.find((item) => item.catalog_slug === offeringSlug);
  return (
    <>
      <ResourceState {...resource} label="order statistics" />
      {report && (report.commerce_enabled
        ? <OfferingStatisticsDetail statistics={orderStatistics(row, offeringSlug)} />
        : <p>Order reporting is unavailable on this appliance.</p>)}
    </>
  );
}
