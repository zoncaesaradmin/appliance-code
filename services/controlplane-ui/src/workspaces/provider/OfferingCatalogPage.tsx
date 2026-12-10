import { EmptyState } from "../../components";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderOfferings } from "./useOfferings";
import { ResourceLink } from "../../platform/ResourceLink";
import { OfferingRow } from "./OfferingRow";

export function OfferingCatalogPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled, requestAccess } = useProviderOfferings(props.providerID);
  const available = catalog.data?.filter((item) => item.enabled);
  return <section className="mobile-workspace__page">
    <h1>Operator offerings</h1>
    <ReadOnlyNotice canManage={canManage} subject="offerings" />
    <ResourceState {...catalog} label="operator offerings" />
    {available && !catalog.error && (available.length ? <ul className="provider-offering-list">{available.map((item) => (
      <OfferingRow key={item.slug} offering={item} canManage={canManage} saving={action.workingFor(item.slug)}
        onToggle={(enabled) => setEnabled(item.slug, enabled)} onRequest={() => requestAccess(item.slug)} />
    ))}</ul> : <EmptyState message="No offerings are currently available from the operator." />)}
    <div><ResourceLink className="button button--secondary" href="/provider/offerings">Enabled offerings</ResourceLink></div>
    <ActionFeedback {...action} />
  </section>;
}
