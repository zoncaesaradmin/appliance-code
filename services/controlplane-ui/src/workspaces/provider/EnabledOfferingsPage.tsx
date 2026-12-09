import React from "react";
import { Card, EmptyState } from "../../components";
import { RowActionsMenu } from "../../components/RowActionsMenu";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderOfferings } from "./useOfferings";
import { offeringModules } from "../../offerings/registry";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { ResourceLink } from "../../platform/ResourceLink";

export function EnabledOfferingsPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled } = useProviderOfferings(props.providerID);
  const enabled = catalog.data?.filter((item) => item.participation?.status === "approved" && item.participation.enabled);
  return <Card title="Enabled offerings" subtitle="Operator-approved offerings enabled for this provider.">
    <ReadOnlyNotice canManage={canManage} subject="offerings" />
    <ResourceState {...catalog} label="operator offerings" />
    {enabled && (enabled.length ? <div className="provider-grid">{enabled.map((item) => {
      const registered = offeringModules.entry(item.slug, "provider");
      return <article className="workspace-resource" key={item.slug}>
        <div className="workspace-resource__heading"><h2>{item.name}</h2>{canManage && item.authorized_actions.includes("disable") && <RowActionsMenu label={`More options for ${item.name}`} actions={[{ id: "disable", label: "Disable", disabled: action.working, onSelect: () => setEnabled(item.slug, false) }]} />}</div>
        <p>{item.description || "No description"}</p><p className="workspace-resource__meta">{item.slug}</p>
        <StatusBadge status="enabled" label="Approved and enabled for this provider" />
        {!item.enabled && <p>Currently unavailable from the operator. You can still disable your participation.</p>}
        {item.participation?.suspended && <p>Participation is suspended.</p>}
        {item.runnable && registered && item.authorized_actions.includes("open") ? <ResourceLink className="button button--secondary" href={`/provider/offerings/${item.slug}`}>Open {item.name}</ResourceLink> : <p>{item.runnable ? "The provider workspace for this offering is not available yet." : "Catalog definition only; application functionality is not available."}</p>}
      </article>;
    })}</div> : <EmptyState message="No offerings are enabled for this provider yet." />)}
    <ResourceLink className="button button--secondary" href="/provider/operator-offerings">Enable offering <span aria-hidden="true">+</span></ResourceLink>
    <ActionFeedback {...action} />
  </Card>;
}
