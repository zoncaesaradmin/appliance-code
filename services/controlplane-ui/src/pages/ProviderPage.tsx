import React from "react";
import { useProviderContext } from "../workspaces/provider/ProviderContext";
import { providerRoute, providerStatisticsSlug } from "../workspaces/provider/routes";
import { ProviderProfilePage } from "../workspaces/provider/ProfilePage";
import { ProviderSettingsPage, providerSettingSections } from "../workspaces/provider/ProviderSettingsPage";
import { ProviderHomePage } from "../workspaces/provider/HomePage";
import { ProviderRolesPage, ProviderStaffPage } from "../workspaces/provider/StaffPage";
import { EnabledOfferingsPage } from "../workspaces/provider/EnabledOfferingsPage";
import { OfferingCatalogPage } from "../workspaces/provider/OfferingCatalogPage";
import { ProviderToolsPage } from "../workspaces/provider/ToolsPage";
import { OfferingStatisticsPage } from "../workspaces/provider/OfferingStatisticsPage";
import { ProviderMenu } from "../workspaces/commerce/ProviderMenu";
import { ProviderWork } from "../workspaces/commerce/Orders";
import { offeringModules } from "../offerings/registry";
import { ResourceLink } from "../platform/ResourceLink";
import { WorkspaceNotifications, WorkspaceSettings } from "../platform/components/WorkspaceAccountPages";

/** Exact route dispatch only. Context is loaded once by ProviderShell. */
export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const { provider, role } = useProviderContext();
  const menu = /^\/provider\/dashboard\/([a-z][a-z0-9-]*)\/(menu|zonities)$/.exec(props.pathname);
  if (menu) {
    const zonities = menu[2] === "zonities";
    return provider?.active && role === "provider-admin"
      ? <ProviderMenu key={`${provider.id}:${menu[1]}:${menu[2]}`} provider={provider.id} slug={menu[1]} zonities={zonities} search={provider.settings?.zonities?.search} />
      : <section className="mobile-workspace__page"><h1>{zonities ? "Zonities" : "Offering menu"}</h1><p>Only provider admins can manage this offering.</p></section>;
  }
  const statisticsSlug = providerStatisticsSlug(props.pathname);
  if (statisticsSlug && provider?.active) return <OfferingStatisticsPage providerID={provider.id} slug={statisticsSlug} />;
  const module = offeringModules.resolve(props.pathname);
  if (module) {
    if (!module.Component) return <section><h1>Offering page not found</h1><ResourceLink href="/provider">Back to dashboard</ResourceLink></section>;
    if (!provider) return <section><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><ResourceLink href="/provider/profile">Complete profile</ResourceLink></section>;
    return <module.Component key={provider.id} pathname={props.pathname} />;
  }
  const settingsSection = providerSettingSections.find(section => section.path === props.pathname);
  if (settingsSection) return <ProviderSettingsPage key={settingsSection.name} section={settingsSection} />;
  const route = providerRoute(props.pathname);
  if (!route) return <section><h1>Provider page not found</h1><a href="/provider">Provider workspace</a></section>;
  if (route === "home") return provider ? <ProviderHomePage providerID={provider.id} canEditMenu={role === "provider-admin" && provider.active} /> : <ProviderProfilePage />;
  if (route === "work") return provider?.active ? <ProviderWork key={`${provider.id}:${window.location.search}`} provider={provider.id} canFulfill={role === "provider-admin" || role === "provider-operator"} /> : <section className="mobile-workspace__page"><h1>Work</h1></section>;
  if (route === "profile") return <ProviderProfilePage key={provider?.id || "new"} />;
  if (route === "notifications") return <WorkspaceNotifications />;
  if (route === "roles") return <ProviderRolesPage />;
  if (route === "settings") return <WorkspaceSettings links={[
    { label: "Provider profile", path: "/provider/profile" },
    ...(provider?.active && role === "provider-admin" ? providerSettingSections : []),
    { label: "Business tools", path: "/provider/tools" }
  ]} />;
  if (route === "tools" || route === "tool-catalog") return <ProviderToolsPage key={`${provider?.id}:${route}`} catalog={route === "tool-catalog"} />;
  if (!provider) return <section><h1>Complete your provider profile</h1><p>A provider profile is required before managing offerings or staff.</p><a href="/provider">Complete profile</a></section>;
  if ((route === "offerings" || route === "catalog") && (!provider.active || role !== "provider-admin")) {
    return <section className="mobile-workspace__page">
      <h1>Offerings</h1>
      <p>Only provider admins can manage this provider’s offerings.</p>
      <ResourceLink href="/provider">Back to dashboard</ResourceLink>
    </section>;
  }
  switch (route) {
    case "staff": return provider.active && role === "provider-admin"
      ? <ProviderStaffPage key={provider.id} provider={provider} />
      : <ProviderRolesPage />;
    case "offerings": return <EnabledOfferingsPage key={provider.id} providerID={provider.id} />;
    case "catalog": return <OfferingCatalogPage key={provider.id} providerID={provider.id} />;
  }
}
