import React from "react";
import { EmptyState } from "../../components";
import { RowActionsMenu } from "../../components/RowActionsMenu";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderOfferings } from "./useOfferings";
import { offeringModules } from "../../offerings/registry";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { ResourceLink } from "../../platform/ResourceLink";
import { ProviderStatistics } from "./OfferingStatisticsPage";

export function EnabledOfferingsPage(props: { providerID: string; dashboard?: boolean }) {
  const { catalog, action, canManage, setEnabled } = useProviderOfferings(props.providerID);
  const enabled = catalog.data?.filter((item) => item.participation?.status === "approved" && item.participation.enabled);
  return <section className="provider-workspace">
    {props.dashboard ? <h2>Your offerings</h2> : <h1>Enabled offerings</h1>}
    {!props.dashboard && <ReadOnlyNotice canManage={canManage} subject="offerings" />}
    <ResourceState {...catalog} label="operator offerings" />
    {enabled && (enabled.length ? <ul className="provider-grid">{enabled.map((item) => {
      const registered = offeringModules.entry(item.slug, "provider");
      const canOpen = item.runnable && registered && item.authorized_actions.includes("open");
      const Heading = props.dashboard ? "h3" : "h2";
      return <li className="workspace-resource" key={item.slug}>
        <div className="workspace-resource__heading">
          <Heading>{props.dashboard
            ? <ResourceLink aria-label={`${item.name} statistics`} href={`/provider/dashboard/${item.slug}`}>{item.name}</ResourceLink>
            : item.name}</Heading>
          {!props.dashboard && canManage && item.authorized_actions.includes("disable") && <RowActionsMenu label={`More options for ${item.name}`} actions={[{ id: "disable", label: "Disable", disabled: action.working, onSelect: () => setEnabled(item.slug, false) }]} />}
        </div>
        {item.description && <p>{item.description}</p>}
        {item.enabled && !item.participation?.suspended && <StatusBadge status="enabled" label="Enabled" />}
        {!item.enabled && <p>Currently unavailable from the operator.</p>}
        {item.participation?.suspended && <p>Participation is suspended.</p>}
        {props.dashboard && !catalog.error && <ProviderStatistics offering={item} providerID={props.providerID} />}
        {canOpen && <ResourceLink className="button button--secondary" href={`/provider/offerings/${item.slug}`}>Open {item.name}</ResourceLink>}
        {!canOpen && !props.dashboard && <p>{item.runnable ? "The provider workspace for this offering is not available yet." : "Catalog definition only; application functionality is not available."}</p>}
      </li>;
    })}</ul> : <EmptyState message="No offerings are enabled for this provider yet." />)}
    {!props.dashboard && <div><ResourceLink className="button button--secondary" href="/provider/operator-offerings">Browse offerings</ResourceLink></div>}
    {!props.dashboard && <ActionFeedback {...action} />}
  </section>;
}
