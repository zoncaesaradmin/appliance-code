import { ResourceLink } from "../ResourceLink";
import type { WorkspaceAccountLink } from "./WorkspaceHeader";

export function WorkspaceSettings({ links }: { links: readonly WorkspaceAccountLink[] }) {
  return (
    <section className="mobile-workspace__page">
      <h1>Settings</h1>
      <div className="mobile-workspace__section button-row">
        {links.map(({ path, label }) => (
          <ResourceLink className="button button--secondary" key={path} href={path}>{label}</ResourceLink>
        ))}
      </div>
    </section>
  );
}

export function WorkspaceNotifications() {
  return (
    <section className="mobile-workspace__page">
      <h1>Notifications</h1>
      <p>Notifications will appear here.</p>
    </section>
  );
}
