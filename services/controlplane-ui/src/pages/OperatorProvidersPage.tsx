import React from "react";
import { PageFrame } from "../components";
import { operatorRoute } from "../workspaces/operator/routes";
import { OperatorProviderNetworkPage } from "../workspaces/operator/ProvidersPage";
import { OperatorOfferingRequestsPage } from "../workspaces/operator/RequestsPage";
import { OperatorOfferingCatalogPage } from "../workspaces/operator/CatalogPage";

export function OperatorProvidersPage(props: { pathname: string }): React.JSX.Element {
  const route = operatorRoute(props.pathname);
  return <PageFrame title="Operator" eyebrow="OPERATOR" description="Manage providers, offering access, and the platform service catalog for this appliance." pathname={props.pathname} onNavigate={() => undefined} tabs={[]}>
    {route === "providers" ? <OperatorProviderNetworkPage /> : route === "requests" ? <OperatorOfferingRequestsPage /> : route === "offerings" ? <OperatorOfferingCatalogPage /> : <p role="alert">Operator page not found.</p>}
  </PageFrame>;
}
