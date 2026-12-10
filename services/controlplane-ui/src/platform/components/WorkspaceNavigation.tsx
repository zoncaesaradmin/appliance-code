import { useEffect, useState } from "react";
import { Icon, type IconName } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";
import "./workspace-navigation.css";

export type WorkspaceDestination = {
  path: string;
  label: string;
  icon: IconName;
};

export function useWorkspaceTabVisit() {
  const [tabVisit, setTabVisit] = useState(0);
  useEffect(() => {
    if (tabVisit) window.scrollTo(0, 0);
  }, [tabVisit]);
  return { tabVisit, visitTab: () => setTabVisit(current => current + 1) };
}

export function WorkspaceNavigation(props: {
  label: string;
  destinations: readonly WorkspaceDestination[];
  activePath?: string;
  onSelect: () => void;
}) {
  return (
    <nav className="workspace-navigation" aria-label={props.label}>
      <ul className="workspace-navigation__list">
        {props.destinations.map(({ path, label, icon }) => (
          <li key={path}>
            <ResourceLink href={path} aria-current={path === props.activePath ? "page" : undefined} onNavigate={props.onSelect}>
              <Icon name={icon} />
              {label}
            </ResourceLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
