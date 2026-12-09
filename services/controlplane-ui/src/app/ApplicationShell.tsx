import React from "react";
import { ApplicationWorkspacePage } from "../pages/ApplicationWorkspacePage";
import type { Session } from "../types";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { WorkspaceNavigation } from "../platform/components/WorkspaceNavigation";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import { customerNavigation, customerNavigationPath } from "../workspaces/customer/routes";
import "../platform/components/workspace.css";

export function ApplicationShell(props: { pathname: string; session: Session; onLogout: () => Promise<void> }) {
  return (
    <ResourceBoundary audience="customer">
      <div className="application-shell mobile-workspace">
        <WorkspaceHeader
          pathname={props.pathname}
          home={{ path: "/app", logo: "/logo-circle.png", label: "Zonited home" }}
          notificationsPath="/app/notifications"
          accountLinks={[
            { label: "Profile", path: "/app/account" },
            { label: "Settings", path: "/app/settings" }
          ]}
          onLogout={props.onLogout}
        />
        <WorkspaceNavigation label="Customer workspace" destinations={customerNavigation} activePath={customerNavigationPath(props.pathname)} />
        <main className="workspace-main application-shell__main">
          <ApplicationWorkspacePage pathname={props.pathname} session={props.session} />
        </main>
      </div>
    </ResourceBoundary>
  );
}
