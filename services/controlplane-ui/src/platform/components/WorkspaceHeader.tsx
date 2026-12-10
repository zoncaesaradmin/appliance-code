import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";
import "./workspace-header.css";

export type WorkspaceAccountLink = { label: string; path: string };

export function WorkspaceHeader(props: {
  pathname: string;
  home: { path: string; logo: string; label: string };
  notificationsPath: string;
  shortcut?: ReactNode;
  accountName?: string;
  accountLinks: readonly WorkspaceAccountLink[];
  onLogout: () => Promise<void>;
}) {
  const [expanded, setExpanded] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const accountButton = useRef<HTMLButtonElement>(null);
  const accountWrap = useRef<HTMLDivElement>(null);
  const menuID = useId();
  useEffect(() => setExpanded(false), [props.pathname]);
  useEffect(() => {
    if (!expanded) return;
    function dismissOutside(event: PointerEvent) {
      if (event.target instanceof Node && !accountWrap.current?.contains(event.target)) setExpanded(false);
    }
    document.addEventListener("pointerdown", dismissOutside);
    return () => document.removeEventListener("pointerdown", dismissOutside);
  }, [expanded]);

  function closeAccount() {
    setExpanded(false);
    accountButton.current?.focus();
  }

  async function signOut() {
    setSigningOut(true);
    closeAccount();
    try {
      await props.onLogout();
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <header className="workspace-header-frame workspace-header">
      <ResourceLink className="workspace-header__home" href={props.home.path} aria-label={props.home.label} onClick={() => setExpanded(false)}>
        <img src={props.home.logo} width={40} height={40} alt="" />
      </ResourceLink>
      <div className="workspace-header__actions">
        {props.shortcut}
        <ResourceLink
          className="workspace-header__icon-link"
          href={props.notificationsPath}
          aria-label="Notifications"
          aria-current={props.pathname === props.notificationsPath ? "page" : undefined}
          onClick={() => setExpanded(false)}
        >
          <Icon name="alerts" />
        </ResourceLink>
        <div
          className="workspace-header__account-wrap"
          ref={accountWrap}
          onBlur={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget)) setExpanded(false);
          }}
          onKeyDown={(event) => {
            if (expanded && event.key === "Escape") {
              event.preventDefault();
              closeAccount();
            }
          }}
        >
          <button
            className="workspace-header__account"
            type="button"
            ref={accountButton}
            aria-label={props.accountName ? `${props.accountName} account` : "Account"}
            aria-expanded={expanded}
            aria-controls={expanded ? menuID : undefined}
            title={props.accountName}
            onClick={() => setExpanded((open) => !open)}
          >
            <strong>{props.accountName || "Account"}</strong>
            <span className="workspace-header__chevron" aria-hidden="true">⌄</span>
          </button>
          {expanded && (
            <div id={menuID} className="workspace-header__menu" role="group" aria-label="Account options">
              {props.accountLinks.map(({ label, path }) => (
                <ResourceLink key={path} href={path} onClick={closeAccount}
                  aria-current={path === props.pathname ? "page" : undefined}>{label}</ResourceLink>
              ))}
              <button type="button" onClick={() => void signOut()} disabled={signingOut}>
                {signingOut ? "Signing out…" : "Sign out"}
              </button>
            </div>
          )}
        </div>
      </div>
    </header>
  );
}
