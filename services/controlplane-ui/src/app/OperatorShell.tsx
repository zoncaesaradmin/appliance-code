import React, { useState } from "react";
import { navigate } from "../lib/navigate";
import { isSystemAdministrator } from "../navigation";
import { RouteView } from "../shell/RouteView";
import type { Session } from "../types";
import "../platform/components/workspace.css";
import "../platform/components/workspace-header.css";
import "../workspaces/operator/shell.css";
import { operatorNavigation as operatorPaths } from "../workspaces/operator/routes";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { useAccountMenu } from "../platform/components/useAccountMenu";
import { captureAuthSession } from "../auth";

export function OperatorShell(props: Parameters<typeof OperatorShellContent>[0]) {
  return <ResourceBoundary audience={`operator:${props.session.operatorUserId}`} key={`${props.session.operatorUserId}:${captureAuthSession().generation}`}><OperatorShellContent {...props} /></ResourceBoundary>;
}

function hasPermission(session: Session, permission: string): boolean {
  return session.permissions.some((item) => item.trim().toLowerCase() === permission);
}

function OperatorShellContent(props: {
  pathname: string;
  session: Session;
  capabilities: string[];
  onLogout: () => Promise<void>;
  onSignedOut: () => void;
}): React.JSX.Element {
  const menu = useAccountMenu(props.pathname);
  const [signingOut, setSigningOut] = useState(false);
  const canManageUsers = isSystemAdministrator(props.session) || hasPermission(props.session, "operators.create");

  async function signOut(): Promise<void> {
    setSigningOut(true);
    try {
      await props.onLogout();
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div className="operator-shell">
      <header className="workspace-header-frame operator-shell__header">
        <button className="operator-shell__brand" type="button" onClick={() => navigate("/operator")} aria-label="Operator workspace home">
          <img className="operator-shell__logo" src="/logo-circle.png" alt="Zonited" />
          <span>
            <strong>Zonited</strong>
            <small>Operator Dashboard</small>
          </span>
        </button>
        <div className="operator-shell__header-actions">
          <span className="operator-shell__account-label">OPERATOR DESK</span>
          <div className="operator-shell__user-wrap" {...menu.wrapperProps}>
            <button
              className="operator-shell__user"
              type="button"
              ref={menu.trigger}
              aria-expanded={menu.expanded}
              aria-controls={menu.expanded ? menu.menuID : undefined}
              onClick={menu.toggle}
            >
              <span className="operator-shell__avatar" aria-hidden="true">{(props.session.displayName || props.session.username).slice(0, 1).toUpperCase()}</span>
              <span className="operator-shell__user-label">
                <strong>{props.session.displayName || props.session.username}</strong>
                <small>Operator user</small>
              </span>
              <span className="operator-shell__chevron" aria-hidden="true">⌄</span>
            </button>
            {menu.expanded ? (
              <div id={menu.menuID} className="workspace-header__menu operator-shell__user-menu" role="group" aria-label="Account options">
                <button type="button" onClick={() => { menu.close(); navigate("/account/profile"); }}>Profile</button>
                <button type="button" onClick={() => { menu.close(); navigate("/account/password"); }}>Change password</button>
                <button type="button" disabled={signingOut} onClick={() => { menu.close(true); void signOut(); }}>
                  {signingOut ? "Signing out…" : "Sign out"}
                </button>
              </div>
            ) : null}
          </div>
        </div>
      </header>

      <nav className="operator-shell__nav" aria-label="Operator workspace">
        <div className="operator-shell__nav-inner">
          {operatorPaths.map((entry) => {
            const active = props.pathname === entry.path;
            return (
              <button
                key={entry.path}
                type="button"
                className={active ? "operator-shell__tab operator-shell__tab--active" : "operator-shell__tab"}
                onClick={() => navigate(entry.path)}
                aria-current={active ? "page" : undefined}
              >
                {entry.label}
              </button>
            );
          })}
          {canManageUsers ? (
            <button
              type="button"
              className={props.pathname.startsWith("/operator/users") ? "operator-shell__tab operator-shell__tab--active" : "operator-shell__tab"}
              onClick={() => navigate("/operator/users")}
              aria-current={props.pathname.startsWith("/operator/users") ? "page" : undefined}
            >
              Team
            </button>
          ) : null}
        </div>
      </nav>

      <main className="operator-shell__main">
        <RouteView
          pathname={props.pathname}
          session={props.session}
          capabilities={props.capabilities}
          onSignedOut={props.onSignedOut}
        />
      </main>
      <footer className="operator-shell__footer">
        <span>Zonited Operator Dashboard</span>
        <span>Provider access · offerings · coverage</span>
      </footer>
    </div>
  );
}
