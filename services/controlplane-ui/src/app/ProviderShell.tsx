import React, { useState } from "react";
import { navigate } from "../lib/navigate";
import { ProviderPage } from "../pages/ProviderPage";

const providerPaths = [
  { label: "Providers", path: "/provider" },
  { label: "Users", path: "/provider/users" },
  { label: "Offerings", path: "/provider/offerings" },
  { label: "Tools", path: "/provider/tools" },
  { label: "Channels", path: "/provider/channels" }
];

export function ProviderShell(props: {
  pathname: string;
  onLogout: () => Promise<void>;
}): React.JSX.Element {
  const [signingOut, setSigningOut] = useState(false);

  async function signOut(): Promise<void> {
    setSigningOut(true);
    try {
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
          <button
            type="button"
            className="provider-shell__signout"
            onClick={() => void signOut()}
            disabled={signingOut}
          >
            {signingOut ? "Signing out…" : "Sign out"}
          </button>
      </header>

      <nav className="provider-shell__nav" aria-label="Provider workspace">
        <div className="provider-shell__nav-inner">
          {providerPaths.map((entry) => {
            const active = props.pathname === entry.path || (entry.path !== "/provider" && props.pathname.startsWith(`${entry.path}/`));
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
        <ProviderPage pathname={props.pathname} />
      </main>

      <footer className="provider-shell__footer">
        <span>Provider access</span>
      </footer>
    </div>
  );
}
