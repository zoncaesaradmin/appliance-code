import React, { useState } from "react";
import { Card, EmptyState } from "../../components";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { operatorResources } from "./resources";
import { OperatorZonityAdministrators } from "./ZonityAdministrators";

export function OperatorProviderNetworkPage() {
  const providers = useResource(operatorClient.listOperatorProviders, { key: operatorResources.providers });
  const [managingZonities, setManagingZonities] = useState(false);
  return <Card title="Provider network" subtitle="Provider identity is independent of offering participation and coverage.">
    <div className="workspace-actions">
      <button className="button button--secondary" type="button" aria-expanded={managingZonities}
        onClick={() => setManagingZonities(open => !open)}>Zonity administrators</button>
    </div>
    {managingZonities && <OperatorZonityAdministrators />}
    <ResourceState {...providers} label="provider network" />
    {providers.data && (providers.data.length ? <div className="workspace-list">{providers.data.map((provider) => <div key={provider.id} className="workspace-resource workspace-resource__heading"><div><strong>{provider.name}</strong><p>{provider.description || "No description"}</p></div><StatusBadge status={provider.active ? "active" : "inactive"} label={provider.active ? "Active" : "Inactive"} /></div>)}</div> : <EmptyState message="No providers yet." />)}
  </Card>;
}
