import type { ReactNode } from "react";

export function WorkspacePageHeading({ title, id, eyebrow, scope, description, back, backAboveTitle, children }: {
  title: ReactNode;
  id?: string;
  eyebrow?: string;
  scope?: { label: string; name: string };
  description?: string;
  back?: ReactNode;
  backAboveTitle?: boolean;
  children?: ReactNode;
}) {
  return <header className="workspace-page-heading">
    {back && backAboveTitle && <div>{back}</div>}
    {eyebrow && <span className="workspace-scope__label">{eyebrow}</span>}
    {scope && <div className="workspace-scope">
      <span className="workspace-scope__label">{scope.label}</span>
      <strong className="workspace-scope__name">{scope.name}</strong>
    </div>}
    <div className="workspace-page-heading__title">
      {back && !backAboveTitle ? <div className="workspace-heading-with-back">{back}<h1 id={id}>{title}</h1></div> : <h1 id={id}>{title}</h1>}
      {children}
    </div>
    {description && <p className="workspace-muted">{description}</p>}
  </header>;
}
