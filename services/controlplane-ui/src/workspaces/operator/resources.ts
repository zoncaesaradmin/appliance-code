export const operatorResources = {
  overview: ["operator", "overview"] as const,
  providers: ["operator", "providers"] as const,
  zonityAdministrators: ["operator", "zonity-administrators"] as const,
  zonityAdministratorPage: (term: string, offset: number) => ["operator", "zonity-administrators", term, offset] as const,
  catalog: ["operator", "catalog"] as const,
  requests: ["operator", "requests"] as const,
  requestPage: (cursor?: string, status = "", limit = 50) => ["operator", "requests", status, limit, cursor || ""] as const,
  users: ["operator", "users"] as const,
  advertisements: ["operator", "advertisements"] as const,
  advertisementZonities: ["operator", "advertisement-zonities"] as const,
  zonityAdvertisementLists: ["operator", "zonity-advertisements"] as const,
  zonityAdvertisements: (zonityID: string) => ["operator", "zonity-advertisements", zonityID] as const
};
