import { offeringModules } from "../../offerings/registry";
import { ActionFeedback, ResourceState } from "./components";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";
import { OfferingRow } from "./OfferingRow";

export function ProviderOfferingsPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled, requestAccess } = useProviderOfferings(props.providerID);
  const offerings = catalog.data?.filter((item) => item.enabled || hasEnabledParticipation(item));
  return <section className="workspace-page">
    <h1 className="sr-only">Offerings</h1>
    <ResourceState {...catalog} label="offerings" empty={offerings?.length === 0 ? "No offerings are available." : undefined} />
    {!!offerings?.length && !catalog.error && <ul className="provider-resource-list" aria-label="Offerings">{offerings.map((item) => {
      const canOpen = hasEnabledParticipation(item) && item.runnable && item.authorized_actions.includes("open") && offeringModules.entry(item.slug, "provider");
      return <OfferingRow key={item.slug} offering={item} canManage={canManage} saving={action.workingFor(item.slug) || catalog.refreshing}
        onToggle={(enabled) => setEnabled(item.slug, enabled)} onRequest={() => requestAccess(item.slug)}
        openPath={canOpen ? `/provider/offerings/${item.slug}` : undefined} />;
    })}</ul>}
    <ActionFeedback {...action} resourceReportsRefresh />
  </section>;
}
