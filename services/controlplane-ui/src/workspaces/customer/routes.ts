import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";

export const customerNavigation = [
  { label: "Offerings", path: "/app", icon: "catalog" },
  { label: "Activity", path: "/app/activity", icon: "files" },
  { label: "Account", path: "/app/account", icon: "user" }
] satisfies readonly WorkspaceDestination[];

export function customerNavigationPath(pathname: string): string {
  if (isCustomerOfferingsHome(pathname) || pathname === "/app/discover" || pathname.startsWith("/app/offerings/")) return "/app";
  return pathname;
}

export function isCustomerOfferingsHome(pathname: string): boolean {
  return ["/", "/app", "/app/", "/app/login"].includes(pathname);
}
