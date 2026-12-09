import React, { useState } from "react";
import { navigate } from "../lib/navigate";
import { ProviderPage } from "../pages/ProviderPage";
import { ProviderContextBoundary } from "../workspaces/provider/ProviderContext";
import { providerNavigation, providerRoute } from "../workspaces/provider/routes";
import "../platform/components/workspace.css";
import "../workspaces/provider/shell.css";
import { ResourceBoundary } from "../platform/ResourceBoundary";

export function ProviderShell(props: Parameters<typeof ProviderShellContent>[0]) {
  return <ResourceBoundary audience="provider"><ProviderShellContent {...props} /></ResourceBoundary>;
}

function ProviderShellContent(props: {
  pathname: string;
  onLogout: () => Promise<void>;
}): React.JSX.Element {
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [signingOut, setSigningOut] = useState(false);

  async function signOut(): Promise<void> {
    setSigningOut(true);
    try {
      setUserMenuOpen(false);
      await props.onLogout();
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div className="provider-shell">
      <header className="provider-shell__header">
        <button type="button" className="provider-shell__brand" onClick={() => navigate("/provider")} aria-label="Provider workspace home">
          Provider workspace
        </button>
        <div className="provider-shell__user-wrap">
          <button
            type="button"
            className="provider-shell__user"
            aria-haspopup="menu"
            aria-expanded={userMenuOpen}
            onClick={() => setUserMenuOpen((open) => !open)}
          >
            <span className="provider-shell__avatar" aria-hidden="true">P</span>
            <span>
              <strong>Provider account</strong>
              <small>Signed-in provider</small>
            </span>
            <span className="provider-shell__chevron" aria-hidden="true">⌄</span>
          </button>
          {userMenuOpen ? (
            <div className="provider-shell__user-menu" role="menu">
              <button type="button" role="menuitem" onClick={() => { setUserMenuOpen(false); navigate("/provider/profile"); }}>Profile</button>
              <button type="button" role="menuitem" disabled={signingOut} onClick={() => void signOut()}>
                {signingOut ? "Signing out…" : "Sign out"}
              </button>
            </div>
          ) : null}
        </div>
      </header>

      <nav className="provider-shell__nav" aria-label="Provider workspace">
        <div className="provider-shell__nav-inner">
          {providerNavigation.map((entry) => {
            const active = entry.routes.includes(providerRoute(props.pathname) || "");
            return (
              <button
                key={entry.path}
                type="button"
                className={active ? "provider-shell__tab provider-shell__tab--active" : "provider-shell__tab"}
                onClick={() => navigate(entry.path)}
                aria-current={active ? "page" : undefined}
              >
                {entry.label}
              </button>
            );
          })}
        </div>
      </nav>

      <main className="provider-shell__main">
        <ProviderContextBoundary><ProviderPage pathname={props.pathname} /></ProviderContextBoundary>
      </main>

      <footer className="provider-shell__footer">
        <span>Provider access</span>
      </footer>
    </div>
  );
}
