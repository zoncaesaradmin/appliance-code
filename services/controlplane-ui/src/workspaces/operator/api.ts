import { requestWithSession } from "../../platform/api/session";
import type { RequestOptions } from "../../platform/api/transport";
import type { CatalogOffering, OfferingAccessRequest, FoundationCatalogPage, FoundationRequestPage, FoundationListQuery } from "../../offerings/contracts";
import type { components, operations } from "../../openapi-types";
import { collectPages } from "../../platform/api/pagination";

type ProviderSummary = components["schemas"]["ProviderSummary"];

export type CatalogUpdate = operations["updateOfferingCatalog"]["requestBody"]["content"]["application/json"]["offerings"][number];
export type ReviewOfferingAccess = operations["reviewOperatorOfferingAccessRequest"]["requestBody"]["content"]["application/json"];

export function createOperatorClient(baseURL = "") {
  const request = <T>(path: string, options: RequestOptions = {}) => requestWithSession<T>(baseURL, `/api/v1/operator${path}`, options);
  return {
    getOverview: (signal?: AbortSignal) => request<components["schemas"]["OperatorOverview"]>("/overview", { signal }),
    listOperatorProviders: async (signal?: AbortSignal) => (await request<{ providers: ProviderSummary[] }>("/providers", { signal })).providers,
    listOfferingCatalog: (signal?: AbortSignal) => collectPages(async (cursor) => {
      const page = await request<FoundationCatalogPage>(`/offerings?${new URLSearchParams({ limit: "100", ...(cursor ? { cursor } : {}) })}`, { signal });
      return { items: page.offerings, nextCursor: page.next_cursor };
    }, signal),
    updateOfferingCatalog: async (offerings: CatalogUpdate[]) => (await request<{ offerings: CatalogOffering[] }>("/offerings", { method: "PUT", body: { offerings } })).offerings,
    listOperatorOfferingAccessRequests: (params: FoundationListQuery = {}, signal?: AbortSignal) => {
      const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== undefined).map(([key, value]) => [key, String(value)]));
      return request<FoundationRequestPage>(`/offering-access-requests${query.size ? `?${query}` : ""}`, { signal });
    },
    reviewOperatorOfferingAccessRequest: (requestID: string, body: ReviewOfferingAccess) => request<OfferingAccessRequest>(`/offering-access-requests/${encodeURIComponent(requestID)}`, { method: "POST", body })
  };
}
export const operatorClient = createOperatorClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
