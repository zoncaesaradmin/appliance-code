export const providerResources = {
  context: (selection?: string) => ["provider", "context", selection || ""] as const,
  contexts: ["provider", "context"] as const,
  staff: (id: string) => ["provider", "staff", id] as const,
  tools: (id?: string) => ["provider", "tools", id || "public"] as const,
  offerings: (id: string) => ["provider", "offerings", id] as const
};
