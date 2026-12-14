import React from "react";
import { RouteView } from "../shell/RouteView";
import type { Session } from "../types";
import "../platform/components/workspace.css";
import "../workspaces/operator/shell.css";
import { canSendOutreach, operatorNavigation as operatorPaths, operatorUserAccess } from "../workspaces/operator/routes";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { WorkspaceMain, WorkspaceSkipLink } from "../platform/components/WorkspaceContent";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import { WorkspaceNavigation, type WorkspaceDestination } from "../platform/components/WorkspaceNavigation";
import { captureAuthSession } from "../auth";

export function OperatorShell(props: Parameters<typeof OperatorShellContent>[0]) {
  return <ResourceBoundary audience={`operator:${props.session.operatorUserId}`} key={`${props.session.operatorUserId}:${captureAuthSession().generation}`}><OperatorShellContent {...props} /></ResourceBoundary>;
}

function OperatorShellContent(props: {
  pathname: string;
  session: Session;
  capabilities: string[];
  onLogout: () => Promise<void>;
  onSignedOut: () => void;
}): React.JSX.Element {
  const userAccess = operatorUserAccess(props.session.permissions);
  const outreachAccess = canSendOutreach(props.session.permissions);
  const destinations: WorkspaceDestination[] = operatorPaths.filter(entry => entry.path !== "/operator/outreach" || outreachAccess);
  if (userAccess.canRead || userAccess.canCreate) destinations.push({ path: "/operator/users", label: "Team" });
  const activePath = props.pathname.startsWith("/operator/users/") ? "/operator/users" : props.pathname;

  return (
    <div className="operator-shell">
      <WorkspaceSkipLink />
      <div className="workspace-header-frame operator-shell__chrome">
        <WorkspaceHeader pathname={props.pathname} tone="dark"
          home={{ path: "/operator", logo: "/logo-circle.png", title: "Zonited", subtitle: "Operator Dashboard" }}
          accountName={props.session.displayName || props.session.username} accountIcon
          accountLinks={[
            { label: "Profile", path: "/account/profile" },
            { label: "Change password", path: "/account/password" }
          ]}
          onLogout={props.onLogout} />
        <WorkspaceNavigation label="Operator workspace" placement="top" destinations={destinations}
          pathname={props.pathname} activePath={activePath} />
      </div>

      <WorkspaceMain pathname={props.pathname}>
        <RouteView
          pathname={props.pathname}
          session={props.session}
          capabilities={props.capabilities}
          onSignedOut={props.onSignedOut}
          operatorWorkspace
        />
      </WorkspaceMain>
      <footer className="operator-shell__footer">
        <span>Zonited Operator Dashboard</span>
        <span>Provider access · offerings · coverage</span>
      </footer>
    </div>
  );
}
