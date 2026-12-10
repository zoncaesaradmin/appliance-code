import React from "react";
import { ApplicationWorkspacePage } from "../pages/ApplicationWorkspacePage";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { WorkspaceNavigation } from "../platform/components/WorkspaceNavigation";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import { CartShortcut } from "../workspaces/customer/CartShortcut";
import { MembershipStatusShortcut } from "../workspaces/customer/MembershipStatus";
import { customerNavigation, customerNavigationPath } from "../workspaces/customer/routes";
import "../platform/components/workspace.css";

export function ApplicationShell(props: { pathname: string; authenticated: boolean; onLogout: () => Promise<void> }) {
  return (
    <ResourceBoundary audience="customer">
      <ApplicationWorkspacePage pathname={props.pathname} authenticated={props.authenticated} layout={(page, selection) => (
        <div className="application-shell mobile-workspace">
          <WorkspaceHeader
            pathname={props.pathname}
            home={{ path: "/app", logo: "/logo-circle.png", label: "Zonited home" }}
            notificationsPath="/app/notifications"
            shortcut={props.authenticated ? <>
              <MembershipStatusShortcut pathname={props.pathname} />
              <CartShortcut pathname={props.pathname} selection={selection} />
            </> : undefined}
            accountLinks={[
              { label: "Profile", path: "/app/account" },
              { label: "Settings", path: "/app/settings" }
            ]}
            onLogout={props.onLogout}
          />
          <WorkspaceNavigation label="Customer workspace" destinations={customerNavigation} activePath={customerNavigationPath(props.pathname)} />
          <main className="workspace-main application-shell__main">{page}</main>
        </div>
      )} />
    </ResourceBoundary>
  );
}
