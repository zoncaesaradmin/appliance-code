export const operatorRoutes = {
  "/operator": { page: "overview", label: "Overview" },
  "/operator/providers": { page: "providers", label: "Providers" },
  "/operator/providers/requests": { page: "requests", label: "Offering requests" },
  "/operator/offerings": { page: "offerings", label: "Offerings" }
} as const;
export const operatorNavigation = Object.entries(operatorRoutes).map(([path, { label }]) => ({ path, label }));
export function operatorRoute(pathname: string) {
  return Object.hasOwn(operatorRoutes, pathname) ? operatorRoutes[pathname as keyof typeof operatorRoutes].page : undefined;
}
