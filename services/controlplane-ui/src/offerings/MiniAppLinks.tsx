type Audience = "customer" | "provider";
type MiniAppLink = { id: string; title: string; audiences: Audience[] };
const appID = /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/;

declare global {
  interface Window { ZON_MINI_APPS?: MiniAppLink[] }
}

export function installedMiniApp(audience: Audience, id: string) {
  return workspaceApps(audience).find(app => app.id === id);
}

export function workspaceApps(audience: Audience) {
  const workspace = audience === "customer" ? "app" : "provider";
  return (window.ZON_MINI_APPS ?? [])
    .filter(app => app.audiences.includes(audience) && appID.test(app.id))
    .map(app => ({ id: app.id, title: app.title, path: `/${workspace}/mini-apps/${app.id}/` }));
}

export function MiniAppLinks({ audience }: { audience: Audience }) {
  const links = workspaceApps(audience);
  if (!links.length) return null;
  return <section className="workspace-section" aria-label="Mini apps">
    {links.map(app => <a className="workspace-resource" key={app.id} href={app.path}>{app.title}</a>)}
  </section>;
}
