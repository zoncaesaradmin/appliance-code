import React from "react";
import { Card, EmptyState } from "../../components";
import { ActionFeedback, OfferingSwitch, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderOfferings } from "./useOfferings";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { ResourceLink } from "../../platform/ResourceLink";

export function OfferingCatalogPage(props: { providerID: string }) {
  const { catalog, action, canManage, setEnabled, requestAccess } = useProviderOfferings(props.providerID);
  const available = catalog.data?.filter((item) => item.enabled);
  return <Card title="Operator offerings" subtitle="Choose operator-supported offerings to enable.">
    <ReadOnlyNotice canManage={canManage} subject="offerings" />
    <ResourceState {...catalog} label="operator offerings" />
    {available && (available.length ? <div className="provider-grid">{available.map((item) => {
      const access = item.participation;
      const enabled = access?.enabled === true;
      const permitted = item.authorized_actions.includes(enabled ? "disable" : "enable");
      const label = access?.status === "approved" ? enabled ? "Enabled for this provider" : "Approved; not enabled" : access?.status === "pending" ? "Approval pending" : access?.status === "rejected" ? "Request rejected" : "Approval required";
      return <article className="workspace-resource" key={item.slug}>
        <h2>{item.name}</h2><p>{item.description || "No description"}</p><p className="workspace-resource__meta">{item.slug}</p>
        {!item.runnable && <p>Catalog definition only; application functionality is not available.</p>}
        <OfferingSwitch name={item.name} enabled={enabled} disabled={!canManage || !permitted || action.workingFor(item.slug)} onChange={() => setEnabled(item.slug, !enabled)} />
        <p><StatusBadge status={access?.status || "unrequested"} label={label} /></p>
        {access?.review_reason && <p>Operator note: {access.review_reason}</p>}
        {access?.suspended && <p>Participation is suspended.</p>}
        {canManage && item.authorized_actions.includes("request") && <button className="button button--primary" type="button" disabled={action.workingFor(item.slug)} onClick={() => requestAccess(item.slug)}>{access?.status === "rejected" ? "Enable again" : "Enable offering"}</button>}
      </article>;
    })}</div> : <EmptyState message="No offerings are currently available from the operator." />)}
    <ResourceLink className="button button--secondary" href="/provider/offerings">Back to enabled offerings</ResourceLink><ActionFeedback {...action} />
  </Card>;
}
