import { useState, type ReactNode } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";
import { useAccountMenu } from "./useAccountMenu";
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
  const menu = useAccountMenu(props.pathname);
  const [signingOut, setSigningOut] = useState(false);

  async function signOut() {
    setSigningOut(true);
    menu.close(true);
    try {
      await props.onLogout();
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <header className="workspace-header-frame workspace-header">
      <ResourceLink className="workspace-header__home" href={props.home.path} aria-label={props.home.label} onClick={() => menu.close()}>
        <img src={props.home.logo} width={40} height={40} alt="" />
      </ResourceLink>
      <div className="workspace-header__actions">
        {props.shortcut}
        <ResourceLink
          className="workspace-header__icon-link"
          href={props.notificationsPath}
          aria-label="Notifications"
          aria-current={props.pathname === props.notificationsPath ? "page" : undefined}
          onClick={() => menu.close()}
        >
          <Icon name="alerts" />
        </ResourceLink>
        <div className="workspace-header__account-wrap" {...menu.wrapperProps}>
          <button
            className="workspace-header__account"
            type="button"
            ref={menu.trigger}
            aria-label={props.accountName ? `${props.accountName} account` : "Account"}
            aria-expanded={menu.expanded}
            aria-controls={menu.expanded ? menu.menuID : undefined}
            title={props.accountName}
            onClick={menu.toggle}
          >
            <strong>{props.accountName || "Account"}</strong>
            <span className="workspace-header__chevron" aria-hidden="true">⌄</span>
          </button>
          {menu.expanded && (
            <div id={menu.menuID} className="workspace-header__menu" role="group" aria-label="Account options">
              {props.accountLinks.map(({ label, path }) => (
                <ResourceLink key={path} href={path} onClick={() => menu.close(true)}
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
