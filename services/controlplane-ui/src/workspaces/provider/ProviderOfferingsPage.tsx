import { installedMiniApp } from "../../offerings/MiniAppLinks";
import { ActionFeedback, ResourceState } from "./components";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";
import { OfferingRow } from "./OfferingRow";

export function ProviderOfferingsPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled, requestAccess } = useProviderOfferings(props.providerID);
  const offerings = catalog.data?.filter((item) => item.enabled || hasEnabledParticipation(item));
  return <section className="workspace-page">
    <h1 className="sr-only">Products &amp; services</h1>
    <ResourceState {...catalog} label="products and services" empty={offerings?.length === 0 ? "No products or services are available." : undefined} />
    {!!offerings?.length && <ul className="provider-resource-list" aria-label="Products & services">{offerings.map((item) => {
      const canOpen = hasEnabledParticipation(item) && item.runnable && item.authorized_actions.includes("open");
      return <OfferingRow key={item.slug} offering={item} canManage={canManage} saving={action.workingFor(item.slug) || catalog.refreshing}
        onToggle={(enabled) => setEnabled(item.slug, enabled)} onRequest={() => requestAccess(item.slug)}
        feedback={<ActionFeedback {...action.feedbackFor(item.slug)} working={action.workingFor(item.slug)}
          resourceReportsRefresh announceSuccessOnly />}
        openPath={canOpen ? installedMiniApp("provider", item.slug, props.providerID)?.path : undefined} />;
    })}</ul>}
  </section>;
}
