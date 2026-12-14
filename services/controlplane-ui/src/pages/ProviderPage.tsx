import React from "react";
import { useProviderContext } from "../workspaces/provider/ProviderContext";
import { providerMenuRoute, providerRoute, providerStatisticsSlug } from "../workspaces/provider/routes";
import { ProviderProfilePage } from "../workspaces/provider/ProfilePage";
import { ProviderSettingsPage } from "../workspaces/provider/ProviderSettingsPage";
import { ProviderZonitiesPage } from "../workspaces/provider/ProviderZonitiesPage";
import { ProviderHomePage } from "../workspaces/provider/HomePage";
import { ProviderRolesPage, ProviderStaffPage } from "../workspaces/provider/StaffPage";
import { ProviderOfferingsPage } from "../workspaces/provider/ProviderOfferingsPage";
import { ProviderMenusPage } from "../workspaces/provider/ProviderMenusPage";
import { ProviderToolsPage } from "../workspaces/provider/ToolsPage";
import { OfferingStatisticsPage } from "../workspaces/provider/OfferingStatisticsPage";
import { ProviderMenu } from "../workspaces/commerce/ProviderMenu";
import { ProviderWork } from "../workspaces/commerce/Orders";
import { offeringModules } from "../offerings/registry";
import { ResourceLink } from "../platform/ResourceLink";
import { WorkspaceNotifications } from "../platform/components/WorkspaceAccountPages";

/** Exact route dispatch only. Context is loaded once by ProviderShell. */
export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const { provider, role } = useProviderContext();
  const internal = provider?.provider_type === "internal";
  const menu = providerMenuRoute(props.pathname);
  if (menu) {
    const zonities = menu[2] === "zonities";
    if (zonities && internal) return <ProviderProfilePage key={provider.id} />;
    return provider?.active && role === "provider-admin"
      ? <ProviderMenu key={`${provider.id}:${menu[1]}:${menu[2]}`} provider={provider.id} slug={menu[1]} zonities={zonities} search={provider.settings?.zonities?.search} />
      : <section className="workspace-page"><h1>{zonities ? "Zonities" : "Offering menu"}</h1><p>Only provider admins can manage this offering.</p></section>;
  }
  const statisticsSlug = providerStatisticsSlug(props.pathname);
  if (statisticsSlug && provider?.active) return <OfferingStatisticsPage providerID={provider.id} slug={statisticsSlug} />;
  const module = offeringModules.resolve(props.pathname);
  if (module) {
    if (!module.Component) return <section className="workspace-page"><h1>Offering page not found</h1><ResourceLink href="/provider">Back to dashboard</ResourceLink></section>;
    if (!provider) return <section className="workspace-page"><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><ResourceLink href="/provider/profile">Complete profile</ResourceLink></section>;
    return <module.Component key={provider.id} pathname={props.pathname} />;
  }
  const route = providerRoute(props.pathname);
  if (!route) return <section className="workspace-page"><h1>Provider page not found</h1><a href="/provider">Provider workspace</a></section>;
  if (route === "home") return provider ? <ProviderHomePage providerID={provider.id} /> : <ProviderProfilePage />;
  if (route === "work") return provider?.active ? <ProviderWork key={`${provider.id}:${window.location.search}`} provider={provider.id} businessName={provider.name} canFulfill={role === "provider-admin" || role === "provider-operator"} /> : <section className="workspace-page"><h1 className="sr-only">Work</h1></section>;
  if (route === "profile" || (internal && (route === "zonities" || route === "settings")))
    return <ProviderProfilePage key={provider?.id || "new"} />;
  if (route === "notifications") return <WorkspaceNotifications />;
  if (route === "roles") return <ProviderRolesPage />;
  if (route === "settings") return <ProviderSettingsPage key={provider?.id || "public"} />;
  if (route === "menus") return provider?.active && role === "provider-admin"
    ? <ProviderMenusPage key={provider.id} provider={provider} />
    : <section className="workspace-page"><h1 className="sr-only">Offering menus</h1><p>Only provider admins can manage offering menus.</p></section>;
  if (route === "zonities") return provider?.active && role === "provider-admin"
    ? <ProviderZonitiesPage key={provider.id} provider={provider} />
    : <section className="workspace-page"><h1>Zonities we serve</h1><p>Only provider admins can manage zonities.</p></section>;
  if (route === "tools") return <ProviderToolsPage key={provider?.id || "public"} />;
  if (!provider) return <section className="workspace-page"><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><a href="/provider">Complete profile</a></section>;
  if (route === "offerings" && (!provider.active || role !== "provider-admin")) {
    return <section className="workspace-page">
      <h1>Offerings</h1>
      <p>Only provider admins can manage this provider’s offerings.</p>
      <ResourceLink href="/provider">Back to dashboard</ResourceLink>
    </section>;
  }
  switch (route) {
    case "staff": return provider.active && role === "provider-admin"
      ? <ProviderStaffPage key={provider.id} provider={provider} />
      : <ProviderRolesPage />;
    case "offerings": return <ProviderOfferingsPage key={provider.id} providerID={provider.id} />;
  }
}
