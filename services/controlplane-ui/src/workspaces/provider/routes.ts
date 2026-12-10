import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";

export const providerRoutes = {
  "/provider": "home",
  "/provider/work": "work",
  "/provider/profile": "profile",
  "/provider/notifications": "notifications",
  "/provider/settings": "settings",
  "/provider/settings/zonities": "settings",
  "/provider/zonities": "zonities",
  "/provider/users": "staff",
  "/provider/roles": "roles",
  "/provider/offerings": "offerings",
  "/provider/operator-offerings": "catalog",
  "/provider/tools": "tools",
  "/provider/tools/catalog": "tools"
} as const;
export type ProviderRoute = typeof providerRoutes[keyof typeof providerRoutes];
export function providerRoute(pathname: string): ProviderRoute | undefined {
  return Object.hasOwn(providerRoutes, pathname) ? providerRoutes[pathname as keyof typeof providerRoutes] : undefined;
}
export const providerNavigation = [
  { label: "Dashboard", path: "/provider", icon: "home" },
  { label: "Work", path: "/provider/work", icon: "files" },
  { label: "Tools", path: "/provider/tools", icon: "manage" }
] satisfies readonly WorkspaceDestination[];

export function providerStatisticsSlug(pathname: string): string | undefined {
  return /^\/provider\/dashboard\/([a-z][a-z0-9]*(?:-[a-z0-9]+)*)$/.exec(pathname)?.[1];
}

export function providerNavigationPath(pathname: string): string {
  if (pathname.startsWith("/provider/offerings/") || pathname.startsWith("/provider/dashboard/")) return "/provider";
  if (pathname === "/provider/tools/catalog") return "/provider/tools";
  return pathname;
}
