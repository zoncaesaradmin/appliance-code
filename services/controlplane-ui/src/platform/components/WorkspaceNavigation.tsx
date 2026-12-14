import { useEffect, useState } from "react";
import { Icon, type IconName } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";
import "./workspace-navigation.css";

export type WorkspaceDestination = {
  path: string;
  label: string;
  icon?: IconName;
};

export function useWorkspaceTabVisit() {
  const [tabVisit, setTabVisit] = useState(0);
  useEffect(() => {
    if (tabVisit) window.scrollTo(0, 0);
  }, [tabVisit]);
  return { tabVisit, visitTab: () => setTabVisit(current => current + 1) };
}

export function WorkspaceNavigation({ label, destinations, pathname, activePath = pathname, placement = "app", onSelect }: {
  label: string;
  destinations: readonly WorkspaceDestination[];
  pathname: string;
  activePath?: string;
  placement?: "app" | "top" | "inline";
  onSelect?: () => void;
}) {
  return (
    <nav className={`workspace-navigation workspace-navigation--${placement}`} aria-label={label}>
      <ul className="workspace-navigation__list">
        {destinations.map(({ path, label, icon }) => (
          <li key={path}>
            <ResourceLink className="workspace-nav-link" href={path}
              aria-current={path === activePath ? (path === pathname ? "page" : "location") : undefined} onNavigate={onSelect}>
              {icon && <Icon name={icon} />}
              {label}
            </ResourceLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
