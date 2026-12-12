import type { ReactNode } from "react";

export function WorkspacePageHeading({ title, scope, description, children }: {
  title: string;
  scope?: { label: string; name: string };
  description?: string;
  children?: ReactNode;
}) {
  return <header className="workspace-page-heading">
    {scope && <div className="workspace-scope">
      <span className="workspace-scope__label">{scope.label}</span>
      <strong className="workspace-scope__name">{scope.name}</strong>
    </div>}
    <div className="workspace-page-heading__title"><h1>{title}</h1>{children}</div>
    {description && <p className="workspace-muted">{description}</p>}
  </header>;
}
