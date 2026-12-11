export const providerResources = {
  context: (selection?: string) => ["provider", "context", selection || ""] as const,
  contexts: ["provider", "context"] as const,
  internalProviderZonities: ["provider", "internal-provider-zonities"] as const,
  staff: (id: string) => ["provider", "staff", id] as const,
  tools: (id?: string) => ["provider", "tools", id || "public"] as const,
  offerings: (id: string) => ["provider", "offerings", id] as const,
  orderStatistics: (id: string) => ["provider", "order-statistics", id] as const,
  statistics: (id: string, slug: string) => ["provider", "offering-statistics", id, slug] as const
};
