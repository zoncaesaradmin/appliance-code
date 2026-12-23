import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";
import { workspaceBackDestination } from "../../platform/components/WorkspaceBack";

export function providerWorkspaceBack(providerID: string, parent: string, label: string, sources = { [parent]: label }) {
  return workspaceBackDestination(sources, {
    href: `${parent}?${new URLSearchParams({ provider_id: providerID })}`, label
  }, url => {
    const scope = url.searchParams.get("provider_id");
    return !scope || scope === providerID;
  });
}

export const providerActivityRoute = "/provider/work";

export const providerRoutes = {
  "/provider": "home",
  [providerActivityRoute]: "activity",
  "/provider/profile": "profile",
  "/provider/notifications": "notifications",
  "/provider/settings": "settings",
  "/provider/settings/zonities": "settings",
  "/provider/zonities": "zonities",
  "/provider/users": "staff",
  "/provider/roles": "roles",
  "/provider/offerings": "offerings",
  "/provider/operator-offerings": "offerings",
  "/provider/menus": "menus",
  "/provider/tools": "tools",
  "/provider/tools/catalog": "tools"
} as const;
export type ProviderRoute = typeof providerRoutes[keyof typeof providerRoutes];
export function providerRoute(pathname: string): ProviderRoute | undefined {
  return Object.hasOwn(providerRoutes, pathname) ? providerRoutes[pathname as keyof typeof providerRoutes] : undefined;
}
const menusDestination: WorkspaceDestination = { label: "Menus", path: "/provider/menus", icon: "catalog" };

export function providerNavigation(canManage: boolean): WorkspaceDestination[] {
  return [
    { label: "Dashboard", path: "/provider", icon: "home" },
    { label: "Activity", path: providerActivityRoute, icon: "files" },
    ...(canManage ? [menusDestination] : []),
    { label: "Tools", path: "/provider/tools", icon: "manage" }
  ];
}

export function providerMenuRoute(pathname: string) {
  return /^\/provider\/dashboard\/([a-z][a-z0-9-]*)\/(menu|zonities)$/.exec(pathname);
}

export function legacyProviderDashboardOffering(pathname: string): string | undefined {
  return /^\/provider\/dashboard\/([a-z][a-z0-9]*(?:-[a-z0-9]+)*)$/.exec(pathname)?.[1];
}

export function providerNavigationPath(pathname: string): string {
  if (providerMenuRoute(pathname)) return menusDestination.path;
  if (legacyProviderDashboardOffering(pathname)) return providerActivityRoute;
  if (pathname.startsWith("/provider/offerings/") || pathname.startsWith("/provider/dashboard/")) return "/provider";
  if (pathname === "/provider/tools/catalog") return "/provider/tools";
  return pathname;
}

export function providerAccountPath(pathname: string): string {
  if (pathname === "/provider/operator-offerings") return "/provider/offerings";
  if (pathname === "/provider/settings/zonities") return "/provider/settings";
  return pathname;
}
