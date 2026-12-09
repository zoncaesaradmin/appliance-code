import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";

export const providerRoutes = {
  "/provider": "home",
  "/provider/work": "work",
  "/provider/profile": "profile",
  "/provider/users": "staff",
  "/provider/offerings": "offerings",
  "/provider/operator-offerings": "catalog",
  "/provider/tools": "tools",
  "/provider/tools/catalog": "tool-catalog"
} as const;
export type ProviderRoute = typeof providerRoutes[keyof typeof providerRoutes];
export function providerRoute(pathname: string): ProviderRoute | undefined {
  return Object.hasOwn(providerRoutes, pathname) ? providerRoutes[pathname as keyof typeof providerRoutes] : undefined;
}
export const providerNavigation = [
  { label: "Dashboard", path: "/provider", icon: "home" },
  { label: "Work", path: "/provider/work", icon: "files" },
  { label: "Offerings", path: "/provider/offerings", icon: "catalog" },
  { label: "Tools", path: "/provider/tools", icon: "manage" }
] satisfies readonly WorkspaceDestination[];

export function providerNavigationPath(pathname: string): string | undefined {
  if (pathname.startsWith("/provider/offerings/") || pathname === "/provider/operator-offerings") {
    return "/provider/offerings";
  }
  if (pathname === "/provider/tools/catalog") return "/provider/tools";
  return pathname;
}
