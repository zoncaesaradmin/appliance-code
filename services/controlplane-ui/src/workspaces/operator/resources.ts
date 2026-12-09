export const operatorResources = {
  overview: ["operator", "overview"] as const,
  providers: ["operator", "providers"] as const,
  catalog: ["operator", "catalog"] as const,
  requests: ["operator", "requests"] as const,
  requestPage: (cursor?: string, status = "", limit = 50) => ["operator", "requests", status, limit, cursor || ""] as const,
  users: ["operator", "users"] as const
};
