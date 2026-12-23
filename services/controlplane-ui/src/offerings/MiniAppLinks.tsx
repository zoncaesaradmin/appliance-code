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
    .filter(app => app.audiences.includes(audience) && appID.test(app.id) && !(audience === "provider" && app.id === "water-can"))
    .map(app => ({ id: app.id, title: app.title, path: `/${workspace}/mini-apps/${app.id}/${scope}` }));
}
