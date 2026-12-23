export const operatorRoutes = {
  "/operator": { page: "overview", label: "Overview" },
  "/operator/providers": { page: "providers", label: "Providers" },
  "/operator/providers/requests": { page: "requests", label: "Access requests" },
  "/operator/offerings": { page: "offerings", label: "Catalog" },
  "/operator/advertisements": { page: "advertisements", label: "Advertisements" },
  "/operator/outreach": { page: "outreach", label: "Outreach" }
} as const;
export const operatorNavigation = Object.entries(operatorRoutes).map(([path, { label }]) => ({ path, label }));

export function operatorUserAccess(permissions: readonly string[]) {
  const granted = new Set(permissions.map(permission => permission.trim().toLowerCase()));
  return { canRead: granted.has("operators.read"), canCreate: granted.has("operators.create") };
}

export function canSendOutreach(permissions: readonly string[]) {
  return permissions.some(permission => permission.trim().toLowerCase() === "outreach.send");
}

export function operatorRoute(pathname: string) {
  return Object.hasOwn(operatorRoutes, pathname) ? operatorRoutes[pathname as keyof typeof operatorRoutes].page : undefined;
}
