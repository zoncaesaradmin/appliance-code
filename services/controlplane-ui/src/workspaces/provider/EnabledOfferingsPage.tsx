import { EmptyState } from "../../components";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";
import { offeringModules } from "../../offerings/registry";
import { ResourceLink } from "../../platform/ResourceLink";
import { OfferingRow } from "./OfferingRow";

export function EnabledOfferingsPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled } = useProviderOfferings(props.providerID);
  const enabled = catalog.data?.filter(hasEnabledParticipation);
  return <section className="mobile-workspace__page">
    <h1>Enabled offerings</h1>
    <ReadOnlyNotice canManage={canManage} subject="offerings" />
    <ResourceState {...catalog} label="operator offerings" />
    {enabled && !catalog.error && (enabled.length ? <ul className="provider-offering-list">{enabled.map((item) => {
      const canOpen = item.runnable && item.authorized_actions.includes("open") && offeringModules.entry(item.slug, "provider");
      return <OfferingRow key={item.slug} offering={item} canManage={canManage} saving={action.workingFor(item.slug)}
        onToggle={(enabled) => setEnabled(item.slug, enabled)} openPath={canOpen ? `/provider/offerings/${item.slug}` : undefined} />;
    })}</ul> : <EmptyState message="No offerings are enabled for this provider yet." />)}
    <div><ResourceLink className="button button--secondary" href="/provider/operator-offerings">Browse offerings</ResourceLink></div>
    <ActionFeedback {...action} />
  </section>;
}
