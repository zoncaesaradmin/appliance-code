import type { WorkspaceDestination } from "../../platform/components/WorkspaceNavigation";

export const customerJoinResultPath = "/app/discover/result";
export const customerMembershipStatusPath = "/app/memberships";

export const customerNavigation = [
  { label: "Offerings", path: "/app", icon: "catalog" },
  { label: "Activity", path: "/app/activity", icon: "files" }
] satisfies readonly WorkspaceDestination[];

export function customerNavigationPath(pathname: string): string {
  if (isCustomerOfferingsHome(pathname) || pathname === "/app/discover" || pathname === "/app/cart" || pathname.startsWith("/app/offerings/")) return "/app";
  return pathname;
}

export function isCustomerOfferingsHome(pathname: string): boolean {
  return ["/", "/app", "/app/", "/app/login"].includes(pathname);
}
