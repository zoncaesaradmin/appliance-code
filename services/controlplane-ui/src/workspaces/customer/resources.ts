export const customerResources = {
  memberships: ["customer", "memberships"] as const,
  orders: ["customer", "orders"] as const,
  advertisements: (zone: string) => ["customer", "advertisements", zone] as const
};
