import React, { useState } from "react";
import { EmptyState } from "../../components";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { operatorResources } from "./resources";
import { OperatorZonityAdministrators } from "./ZonityAdministrators";
import "./providers.css";

export function OperatorProviderNetworkPage() {
  const providers = useResource(operatorClient.listOperatorProviders, { key: operatorResources.providers });
  const [managingZonities, setManagingZonities] = useState(false);
  return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Providers">
      <button className="button button--secondary" type="button" aria-expanded={managingZonities} aria-controls="operator-zonity-administrators"
        onClick={() => setManagingZonities(open => !open)}>{managingZonities ? "Close assignments" : "Zonity administrators"}</button>
    </WorkspacePageHeading>
    <div id="operator-zonity-administrators" hidden={!managingZonities}>
      {managingZonities && <OperatorZonityAdministrators />}
    </div>
    <section aria-labelledby="operator-provider-network" className="operator-provider-section">
      <h2 id="operator-provider-network">Provider network</h2>
      <ResourceState {...providers} label="provider network" />
      {!!providers.data?.length && <ul className="workspace-list operator-workspace-list">
        {providers.data.map((provider) => <li key={provider.id} className="workspace-resource operator-provider-row">
          <div>
            <strong>{provider.name}</strong>
            <p className="workspace-muted">{provider.provider_type === "internal" ? "Internal provider" : "External provider"}</p>
            {provider.managed_zonities?.map(zonity => <p key={zonity.id} className="workspace-muted">{zonity.name}</p>)}
            {provider.description && <p className="workspace-muted">{provider.description}</p>}
          </div>
          <StatusBadge status={provider.active ? "active" : "inactive"} label={provider.active ? "Active" : "Inactive"} />
        </li>)}
      </ul>}
      {providers.data?.length === 0 && !providers.error && !providers.refreshing && <EmptyState message="No providers yet." />}
    </section>
  </section>;
}
