import React from "react";
import { Card, EmptyState } from "../../components";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { operatorResources } from "./resources";

export function OperatorProviderNetworkPage() {
  const providers = useResource(operatorClient.listOperatorProviders, { key: operatorResources.providers });
  return <Card title="Provider network" subtitle="Provider identity is independent of offering participation and coverage.">
    <ResourceState {...providers} label="provider network" />
    {providers.data && (providers.data.length ? <div className="workspace-list">{providers.data.map((provider) => <div key={provider.id} className="workspace-resource workspace-resource__heading"><div><strong>{provider.name}</strong><p>{provider.description || "No description"}</p></div><StatusBadge status={provider.active ? "active" : "inactive"} label={provider.active ? "Active" : "Inactive"} /></div>)}</div> : <EmptyState message="No providers yet." />)}
  </Card>;
}
