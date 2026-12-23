import React, { useEffect, useState, type Dispatch, type SetStateAction } from "react";
import { navigate } from "../lib/navigate";
import { useProviderContext } from "../workspaces/provider/ProviderContext";
import { legacyProviderDashboardOffering, providerActivityRoute, providerMenuRoute, providerRoute } from "../workspaces/provider/routes";
import { ProviderProfilePage } from "../workspaces/provider/ProfilePage";
import { ProviderSettingsPage } from "../workspaces/provider/ProviderSettingsPage";
import { ProviderZonitiesPage } from "../workspaces/provider/ProviderZonitiesPage";
import { ProviderHomePage } from "../workspaces/provider/HomePage";
import { ProviderRolesPage, ProviderStaffPage } from "../workspaces/provider/StaffPage";
import { ProviderOfferingsPage } from "../workspaces/provider/ProviderOfferingsPage";
import { ProviderMenusPage } from "../workspaces/provider/ProviderMenusPage";
import { ProviderToolsPage } from "../workspaces/provider/ToolsPage";
import { ProviderMenu } from "../workspaces/commerce/ProviderMenu";
import { ProviderWork } from "../workspaces/commerce/Orders";
import { ResourceLink } from "../platform/ResourceLink";
import { deviceTimeZone } from "../platform/timeZone";
import { WorkspaceNotifications } from "../platform/components/WorkspaceAccountPages";
import type { SettingsEdits } from "../platform/components/SettingsForm";

type ProviderPageProps = { pathname: string; choosingWorkType?: boolean };

export function ProviderPage({ tabVisit, ...props }: ProviderPageProps & { tabVisit?: number }): React.JSX.Element {
  const [settingsEdits, setSettingsEdits] = useState<SettingsEdits>({});
  return <ProviderRouteContent key={tabVisit} {...props} settingsEdits={settingsEdits} setSettingsEdits={setSettingsEdits} />;
}

/** Exact route dispatch only. Context is loaded once by ProviderShell. */
function ProviderRouteContent({ settingsEdits, setSettingsEdits, ...props }: ProviderPageProps & {
  settingsEdits: SettingsEdits; setSettingsEdits: Dispatch<SetStateAction<SettingsEdits>>;
}): React.JSX.Element {
  const { provider, role } = useProviderContext();
  const internal = provider?.provider_type === "internal";
  const menu = providerMenuRoute(props.pathname);
  if (menu) {
    const zonities = menu[2] === "zonities";
    if (zonities && internal) return <ProviderProfilePage key={provider.id} />;
    return provider?.active && role === "provider-admin"
      ? <ProviderMenu key={`${provider.id}:${menu[1]}:${menu[2]}`} provider={provider.id} slug={menu[1]} zonities={zonities} search={provider.settings?.zonities?.search} />
      : <section className="workspace-page"><h1>{zonities ? "Zonities" : "Menu"}</h1><p>Only provider admins can manage this menu.</p></section>;
  }
  const bookmarkedOffering = legacyProviderDashboardOffering(props.pathname);
  if (bookmarkedOffering) return <ProviderActivityBookmark offering={bookmarkedOffering} />;
  const route = providerRoute(props.pathname);
  if (!route) return <section className="workspace-page"><h1>Provider page not found</h1><a href="/provider">Provider workspace</a></section>;
  if (route === "home") return provider ? <ProviderHomePage providerID={provider.id} active={provider.active} /> : <ProviderProfilePage choosingWorkType={props.choosingWorkType} />;
  if (route === "activity") return provider?.active ? <ProviderWork key={`${provider.id}:${window.location.search}`} provider={provider.id}
    timeZone={provider.settings?.business?.time_zone || deviceTimeZone()}
    canManage={role === "provider-admin"} canFulfill={role === "provider-admin" || role === "provider-operator"} /> : <section className="workspace-page"><h1 className="sr-only">Activity</h1></section>;
  if (route === "profile" || (internal && (route === "zonities" || route === "settings")))
    return <ProviderProfilePage key={provider?.id || "new"} choosingWorkType={props.choosingWorkType} />;
  if (route === "notifications") return <WorkspaceNotifications />;
  if (route === "roles") return <ProviderRolesPage />;
  if (route === "settings") return <ProviderSettingsPage key={provider?.id || "public"}
    fromCoverage={props.pathname === "/provider/settings/zonities"} edits={settingsEdits} setEdits={setSettingsEdits} />;
  if (route === "menus") return provider?.active && role === "provider-admin"
    ? <ProviderMenusPage key={provider.id} provider={provider} />
    : <section className="workspace-page"><h1 className="sr-only">Menus</h1><p>Only provider admins can manage menus.</p></section>;
  if (route === "zonities") return provider?.active && role === "provider-admin"
    ? <ProviderZonitiesPage key={provider.id} provider={provider} />
    : <section className="workspace-page"><h1>Zonities we serve</h1><p>Only provider admins can manage zonities.</p></section>;
  if (route === "tools") return <ProviderToolsPage key={provider?.id || "public"} />;
  if (!provider) return <section className="workspace-page"><h1>Complete your provider profile</h1><p>Complete your profile to manage your catalog and staff.</p><a href="/provider">Complete profile</a></section>;
  if (route === "offerings" && (!provider.active || role !== "provider-admin")) {
    return <section className="workspace-page">
      <h1>Products &amp; services</h1>
      <p>Only provider admins can manage products and services.</p>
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

function ProviderActivityBookmark({ offering }: { offering: string }) {
  useEffect(() => {
    const url = new URL(window.location.href);
    url.searchParams.set("offering", offering);
    navigate(providerActivityRoute + url.search + url.hash, true);
  }, [offering]);
  return null;
}
