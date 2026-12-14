import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";

export const customerJoinResultPath = "/app/discover/result";
export const customerMembershipStatusPath = "/app/memberships";

export const customerNavigation = [
  { label: "Dashboard", path: "/app", icon: "home" },
  { label: "Offerings", path: "/app/offerings", icon: "catalog" },
  { label: "Activity", path: "/app/activity", icon: "files" }
] satisfies readonly WorkspaceDestination[];

export const customerWorkspacePaths = [
  ...customerNavigation.map(({ path }) => path), customerMembershipStatusPath, customerJoinResultPath,
  "/app/account", "/app/cart", "/app/discover", "/app/login", "/app/notifications", "/app/settings"
];

export function customerNavigationPath(pathname: string): string {
  if (["/", "/app/", "/app/login"].includes(pathname)) return "/app";
  if (isCustomerOfferingsHome(pathname) || pathname === "/app/discover" || pathname === "/app/cart" || pathname.startsWith("/app/offerings/")) return "/app/offerings";
  return pathname;
}

export function isCustomerOfferingsHome(pathname: string): boolean {
  return pathname === "/app/offerings" || pathname === "/app/offerings/";
}
