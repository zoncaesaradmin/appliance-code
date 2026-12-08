export const providerRoutes = {
  "/provider": "profile",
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
  { label: "Profile", path: "/provider", routes: ["profile"] },
  { label: "Offerings", path: "/provider/offerings", routes: ["offerings", "catalog"] },
  { label: "Business tools", path: "/provider/tools", routes: ["tools", "tool-catalog"] },
  { label: "Staff", path: "/provider/users", routes: ["staff"] }
];
