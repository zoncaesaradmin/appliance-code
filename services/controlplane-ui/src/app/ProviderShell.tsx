import React from "react";
import { ProviderPage } from "../pages/ProviderPage";
import { ProviderContextBoundary } from "../workspaces/provider/ProviderContext";
import { providerAccountPath, providerNavigation, providerNavigationPath } from "../workspaces/provider/routes";
import { providerRoleLabel } from "../workspaces/provider/roles";
import { WorkspaceNavigation, useWorkspaceTabVisit } from "../platform/components/WorkspaceNavigation";
import { WorkspaceMain, WorkspaceSkipLink } from "../platform/components/WorkspaceContent";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import "../platform/components/workspace.css";
import "../workspaces/provider/shell.css";
import { ResourceBoundary } from "../platform/ResourceBoundary";

export function ProviderShell(props: { pathname: string; choosingWorkType?: boolean; onLogout: () => Promise<void> }) {
  const { tabVisit, visitTab } = useWorkspaceTabVisit();
  const requestedProvider = new URLSearchParams(window.location.search).get("provider_id") || undefined;
  function rememberProvider(id?: string) {
    const url = new URL(window.location.href);
    if (id) url.searchParams.set("provider_id", id);
    else url.searchParams.delete("provider_id");
    if (url.href !== window.location.href) window.history.replaceState(window.history.state, "", url);
  }
  return (
    <ResourceBoundary audience="provider">
      <ProviderContextBoundary initialProviderID={requestedProvider} onSelectProvider={rememberProvider} allowUnselectedProvider={props.pathname === "/provider/roles" || props.pathname === "/provider/profile"} layout={(content, { provider, role, canManage, hasProviders }) => (
        <div className="provider-shell mobile-workspace">
          <WorkspaceSkipLink />
          <WorkspaceHeader
            pathname={props.pathname}
            home={{ path: "/provider", logo: "/provider-logo-square.png", label: "Provider workspace home" }}
            notificationsPath="/provider/notifications"
            accountName={provider?.provider_type === "internal"
              ? provider.managed_zonities?.map(zone => zone.name).join(", ") || "Zonity Admin Team"
              : provider?.name}
            accountRole={provider?.provider_type === "internal" ? providerRoleLabel(role) : undefined}
            accountPath={providerAccountPath(props.pathname)}
            accountLinks={[
              { label: "Profile", path: "/provider/profile" },
              ...(canManage ? [
                { label: "Products & services", path: "/provider/offerings" },
                ...(provider?.provider_type !== "internal" ? [{ label: "Zonities we serve", path: "/provider/zonities" }] : []),
                { label: "Staff", path: "/provider/users" }
              ] : hasProviders ? [{ label: "My roles", path: "/provider/roles" }] : []),
              ...(provider?.provider_type !== "internal" ? [{ label: "Settings", path: "/provider/settings" }] : [])
            ]}
            onLogout={props.onLogout}
          />
          <WorkspaceNavigation label="Provider workspace" destinations={providerNavigation(canManage)} pathname={props.pathname}
            activePath={providerNavigationPath(props.pathname)} onSelect={visitTab} />
          <WorkspaceMain pathname={props.pathname}>{content}</WorkspaceMain>
        </div>
      )}>
        <ProviderPage tabVisit={tabVisit} pathname={props.pathname} choosingWorkType={props.choosingWorkType} />
      </ProviderContextBoundary>
    </ResourceBoundary>
  );
}
