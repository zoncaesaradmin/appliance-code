import React from "react";
import { useProviderContext } from "../workspaces/provider/ProviderContext";
import { providerRoute } from "../workspaces/provider/routes";
import { ProviderProfilePage } from "../workspaces/provider/ProfilePage";
import { ProviderHomePage } from "../workspaces/provider/HomePage";
import { ProviderStaffPage } from "../workspaces/provider/StaffPage";
import { EnabledOfferingsPage } from "../workspaces/provider/EnabledOfferingsPage";
import { OfferingCatalogPage } from "../workspaces/provider/OfferingCatalogPage";
import { ProviderToolsPage } from "../workspaces/provider/ToolsPage";
import { offeringModules } from "../offerings/registry";
import { ResourceLink } from "../platform/ResourceLink";

/** Exact route dispatch only. Context is loaded once by ProviderShell. */
export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const { provider } = useProviderContext();
  const module = offeringModules.resolve(props.pathname);
  if (module) {
    if (!module.Component) return <section><h1>Offering page not found</h1><a href="/provider/offerings">Enabled offerings</a></section>;
    if (!provider) return <section><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><ResourceLink href="/provider/profile">Complete profile</ResourceLink></section>;
    return <module.Component key={provider.id} pathname={props.pathname} />;
  }
  const route = providerRoute(props.pathname);
  if (!route) return <section><h1>Provider page not found</h1><a href="/provider">Provider workspace</a></section>;
  if (route === "home") return provider ? <ProviderHomePage provider={provider} /> : <ProviderProfilePage />;
  if (route === "profile") return <ProviderProfilePage key={provider?.id || "new"} />;
  if (route === "tools" || route === "tool-catalog") return <ProviderToolsPage key={`${provider?.id}:${route}`} catalog={route === "tool-catalog"} />;
  if (!provider) return <section><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><a href="/provider">Complete profile</a></section>;
  switch (route) {
    case "work": return <section className="mobile-workspace__page">
      <h1>Work</h1>
      <div className="mobile-workspace__section">
        <p>Requests will appear here when an offering supports them.</p>
        <ResourceLink className="button button--secondary" href="/provider/offerings">View offerings</ResourceLink>
      </div>
    </section>;
    case "staff": return <ProviderStaffPage key={provider.id} providerID={provider.id} />;
    case "offerings": return <EnabledOfferingsPage key={provider.id} providerID={provider.id} />;
    case "catalog": return <OfferingCatalogPage key={provider.id} providerID={provider.id} />;
  }
}
