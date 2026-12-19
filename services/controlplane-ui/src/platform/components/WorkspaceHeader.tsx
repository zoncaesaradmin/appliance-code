import { useState, type ReactNode } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";
import { useAccountMenu } from "./useAccountMenu";
import "./workspace-header.css";
import "./workspace-navigation.css";

export type WorkspaceAccountLink = { label: string; path: string };

export function WorkspaceHeader(props: {
  pathname: string;
  home: { path: string; logo: string; label?: string; title?: string; subtitle?: string };
  notificationsPath?: string;
  shortcut?: ReactNode;
  accountName?: string;
  accountRole?: string;
  accountIcon?: boolean;
  accountLinks: readonly WorkspaceAccountLink[];
  accountPath?: string;
  tone?: "light" | "dark";
  onLogout: () => Promise<void>;
}) {
  const menu = useAccountMenu(props.pathname);
  const [signingOut, setSigningOut] = useState(false);
  const accountPath = props.accountPath ?? props.pathname;
  const accountCurrent = props.accountLinks.some(({ path }) => path === accountPath);
  const accountName = props.accountName || "Account";
  const accountLabel = props.accountRole ? `${props.accountRole} · ${accountName}` : props.accountName;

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
    <header className={`workspace-header${props.tone === "dark" ? " workspace-header--dark" : ""}`}>
      <ResourceLink className="workspace-header__home" href={props.home.path} aria-label={props.home.label} onNavigate={() => menu.close()}>
        <img src={props.home.logo} width={40} height={40} alt="" />
        {props.home.title && <span className="workspace-header__identity">
          <strong>{props.home.title}</strong>
          {props.home.subtitle && <small>{props.home.subtitle}</small>}
        </span>}
      </ResourceLink>
      <div className="workspace-header__actions">
        {props.shortcut}
        {props.notificationsPath && <ResourceLink
          className="workspace-icon-control workspace-header__icon-link"
          href={props.notificationsPath}
          aria-label="Notifications"
          title="Notifications"
          aria-current={props.pathname === props.notificationsPath ? "page" : undefined}
          onNavigate={() => menu.close()}
        >
          <Icon name="alerts" />
        </ResourceLink>}
        <div className="workspace-header__account-wrap" {...menu.wrapperProps}>
          <button
            className="workspace-header__account"
            type="button"
            ref={menu.trigger}
            aria-label={accountLabel ? `${accountLabel} account` : "Account"}
            aria-expanded={menu.expanded}
            aria-controls={menu.expanded ? menu.menuID : undefined}
            data-current={accountCurrent || undefined}
            title={accountLabel}
            onClick={menu.toggle}
          >
            {props.accountIcon && <Icon name="user" className="workspace-header__account-icon" />}
            {props.accountRole && <strong className="workspace-header__account-role">{props.accountRole} ·</strong>}
            <strong className="workspace-header__account-name">{accountName}</strong>
            <span className="workspace-header__chevron" aria-hidden="true" />
          </button>
          {menu.expanded && (
            <div id={menu.menuID} className="workspace-header__menu" role="group" aria-label="Account options">
              {props.accountLinks.map(({ label, path }) => (
                <ResourceLink key={path} className="workspace-nav-link" href={path} onNavigate={() => menu.close(true)}
                  aria-current={path === accountPath ? (path === props.pathname ? "page" : "location") : undefined}>{label}</ResourceLink>
              ))}
              <button className="workspace-nav-link" type="button" onClick={() => void signOut()} disabled={signingOut}>
                {signingOut ? "Signing out…" : "Sign out"}
              </button>
            </div>
          )}
        </div>
      </div>
    </header>
  );
}
