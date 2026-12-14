import React from "react";
import { customerBillsPath } from "../offerings/monthly-fee/CustomerBills";
import { ApplicationWorkspacePage } from "../pages/ApplicationWorkspacePage";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { WorkspaceNavigation, useWorkspaceTabVisit } from "../platform/components/WorkspaceNavigation";
import { WorkspaceMain, WorkspaceSkipLink } from "../platform/components/WorkspaceContent";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import { CartShortcut } from "../workspaces/customer/CartShortcut";
import { MembershipStatusShortcut } from "../workspaces/customer/MembershipStatus";
import { customerMembershipStatusPath, customerNavigation, customerNavigationPath } from "../workspaces/customer/routes";
import "../platform/components/workspace.css";

export function ApplicationShell(props: { pathname: string; authenticated: boolean; onLogout: () => Promise<void> }) {
  const { tabVisit, visitTab } = useWorkspaceTabVisit();
  return (
    <ResourceBoundary audience="customer">
      <ApplicationWorkspacePage pathname={props.pathname} authenticated={props.authenticated} layout={(page, selection) => (
        <div className="application-shell mobile-workspace">
          <WorkspaceSkipLink />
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
              { label: "My Zonities", path: customerMembershipStatusPath },
              { label: "Bills", path: customerBillsPath },
              { label: "Settings", path: "/app/settings" }
            ]}
            onLogout={props.onLogout}
          />
          <WorkspaceNavigation label="Customer workspace" destinations={customerNavigation} pathname={props.pathname}
            activePath={customerNavigationPath(props.pathname)} onSelect={visitTab} />
          <WorkspaceMain pathname={props.pathname}><React.Fragment key={tabVisit}>{page}</React.Fragment></WorkspaceMain>
        </div>
      )} />
    </ResourceBoundary>
  );
}
