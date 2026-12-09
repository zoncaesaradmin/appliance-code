export const consoleResources = {
  licensing: ["console", "licensing"] as const,
  profiles: ["console", "profiles"] as const,
  metadata: ["console", "metadata"] as const,
  dns: ["console", "dns"] as const,
  registryGrants: (enabled: boolean) => ["console", "registry", "grants", enabled] as const,
  inference: {
    runtime: ["console", "inference", "runtime"] as const,
    models: ["console", "inference", "models"] as const,
    catalog: ["console", "inference", "catalog"] as const,
    nodes: ["console", "inference", "nodes"] as const
  },
  identity: ["console", "identity"] as const
};
