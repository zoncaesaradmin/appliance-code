import React from "react";
import { navigate } from "../lib/navigate";
import { ApplicationWorkspacePage } from "../pages/ApplicationWorkspacePage";
import type { Session } from "../types";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { WorkspaceNavigation } from "../platform/components/WorkspaceNavigation";
import { customerNavigation, customerNavigationPath } from "../workspaces/customer/routes";
import "../platform/components/workspace.css";

export function ApplicationShell(props: Parameters<typeof ApplicationShellContent>[0]) {
  return <ResourceBoundary audience="customer"><ApplicationShellContent {...props} /></ResourceBoundary>;
}

function ApplicationShellContent(props: {
  pathname: string;
  session: Session;
  onLogout: () => Promise<void>;
}): React.JSX.Element {
  return (
    <div className="application-shell mobile-workspace">
      <header className="application-shell__header">
        <button className="application-shell__brand" type="button" aria-label="Zonited home" onClick={() => navigate("/app")}>
          <img className="application-shell__logo" src="/logo-circle.png" alt="Zonited" />
          <span>
            <strong>Zonited</strong>
          </span>
        </button>
      </header>
      <main className="application-shell__main">
        <ApplicationWorkspacePage pathname={props.pathname} session={props.session} onLogout={props.onLogout} />
      </main>
      <WorkspaceNavigation label="Customer workspace" destinations={customerNavigation} activePath={customerNavigationPath(props.pathname)} />
    </div>
  );
}
