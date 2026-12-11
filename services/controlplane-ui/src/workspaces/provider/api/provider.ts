import { requestJSON, type RequestOptions } from "../../../platform/api/transport";
import type { paths } from "../../../openapi-types";
import type { AddProviderMemberRequest, BusinessTool, CreateInternalProviderRequest, CreateProviderRequest, EligibleProviderZonities, ProviderContext, ProviderMembership, ProviderSettings, ProviderSummary, ProviderTool, UpdateProviderRequest, SetProviderToolRequest } from "./types";

// Use the checked templates themselves to construct URLs, rather than repeating suffixes.
const routes = {
  context: "/api/provider/v1/provider/me",
  providers: "/api/provider/v1/provider/providers",
  internalProviders: "/api/provider/v1/provider/internal-providers",
  eligibleZonities: "/api/provider/v1/provider/eligible-zonities",
  profile: "/api/provider/v1/provider/providers/{providerID}",
  settings: "/api/provider/v1/provider/providers/{providerID}/settings",
  members: "/api/provider/v1/provider/providers/{providerID}/users",
  toolCatalog: "/api/provider/v1/provider/tools",
  tools: "/api/provider/v1/provider/providers/{providerID}/tools",
  tool: "/api/provider/v1/provider/providers/{providerID}/tools/{toolID}"
} as const satisfies Record<string, keyof paths>;

const providerPath = (route: string, id: string) => route.replace("{providerID}", encodeURIComponent(id));

export function createProviderClient(baseURL = "") {
  const request = <T>(path: string, options: RequestOptions = {}) => requestJSON<T>(baseURL, path, { ...options, credentials: "include" });
  return {
    getProviderContext: (providerID?: string, signal?: AbortSignal) => request<ProviderContext>(`${routes.context}${providerID ? `?${new URLSearchParams({ provider_id: providerID })}` : ""}`, { signal }),
    listProviders: async (signal?: AbortSignal) => (await request<{ providers: ProviderSummary[] }>(routes.providers, { signal })).providers,
    createProvider: (body: CreateProviderRequest) => request<ProviderSummary>(routes.providers, { method: "POST", body }),
    listInternalProviderZonities: (location: { latitude: number; longitude: number }, offset: number, signal?: AbortSignal) => {
      const query = new URLSearchParams({ latitude: String(location.latitude), longitude: String(location.longitude) });
      if (offset > 0) query.set("offset", String(offset));
      return request<EligibleProviderZonities>(`${routes.eligibleZonities}?${query}`, { signal });
    },
    createInternalProvider: (body: CreateInternalProviderRequest) => request<ProviderSummary>(routes.internalProviders, { method: "POST", body }),
    updateProvider: (id: string, body: UpdateProviderRequest) => request<ProviderSummary>(providerPath(routes.profile, id), { method: "PATCH", body }),
    updateSettings: (id: string, body: ProviderSettings) => request<ProviderSettings>(providerPath(routes.settings, id), { method: "PATCH", body }),
    listProviderMembers: async (id: string, signal?: AbortSignal) => (await request<{ members: ProviderMembership[] }>(providerPath(routes.members, id), { signal })).members,
    addProviderMember: (id: string, body: AddProviderMemberRequest) => request<ProviderMembership>(providerPath(routes.members, id), { method: "POST", body }),
    listBusinessTools: async (signal?: AbortSignal) => (await request<{ tools: BusinessTool[] }>(routes.toolCatalog, { signal })).tools,
    listProviderTools: async (id: string, signal?: AbortSignal) => (await request<{ tools: ProviderTool[] }>(providerPath(routes.tools, id), { signal })).tools,
    setProviderTool: (id: string, toolID: string, body: SetProviderToolRequest) => request<ProviderTool>(providerPath(routes.tool, id).replace("{toolID}", encodeURIComponent(toolID)), { method: "PATCH", body })
  };
}
export const providerClient = createProviderClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
