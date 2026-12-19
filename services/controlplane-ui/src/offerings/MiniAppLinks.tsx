type Audience = "customer" | "provider";
type MiniAppLink = { id: string; title: string; audiences: Audience[] };
const appID = /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/;

declare global {
  interface Window { ZON_MINI_APPS?: MiniAppLink[] }
}

export function installedMiniApp(audience: Audience, id: string, providerID?: string) {
  return workspaceApps(audience, providerID).find(app => app.id === id);
}

export function workspaceApps(audience: Audience, providerID?: string) {
  const workspace = audience === "customer" ? "app" : "provider";
  const scope = audience === "provider" && providerID ? `?${new URLSearchParams({ provider_id: providerID })}` : "";
  return (window.ZON_MINI_APPS ?? [])
    .filter(app => app.audiences.includes(audience) && appID.test(app.id))
    .map(app => ({ id: app.id, title: app.title, path: `/${workspace}/mini-apps/${app.id}/${scope}` }));
}

export function MiniAppLinks({ audience, providerID }: { audience: Audience; providerID?: string }) {
  const links = workspaceApps(audience, providerID);
  if (!links.length) return null;
  return <section className="workspace-section" aria-label="Mini apps">
    {links.map(app => <a className="workspace-resource" key={app.id} href={app.path}>{app.title}</a>)}
  </section>;
}
