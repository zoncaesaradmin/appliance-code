type Audience = "customer" | "provider";
type MiniAppLink = { id: string; title: string; audiences: Audience[] };

declare global {
  interface Window { ZON_MINI_APPS?: MiniAppLink[] }
}

export function installedMiniAppPath(audience: Audience, id: string) {
  if (!/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(id)) return undefined;
  if (!window.ZON_MINI_APPS?.some(app => app.id === id && app.audiences.includes(audience))) return undefined;
  return `/${audience === "customer" ? "app" : "provider"}/mini-apps/${id}/`;
}

export function MiniAppLinks({ audience }: { audience: Audience }) {
  const links = (window.ZON_MINI_APPS ?? []).filter(app =>
    app.audiences.includes(audience) && /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(app.id));
  if (!links.length) return null;
  const workspace = audience === "customer" ? "app" : "provider";
  return <section className="workspace-section" aria-label="Mini apps">
    {links.map(app => <a className="workspace-resource" key={app.id} href={`/${workspace}/mini-apps/${app.id}/`}>{app.title}</a>)}
  </section>;
}
