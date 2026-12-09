import { requestJSON, type RequestOptions } from "../../../platform/api/transport";
import { collectPages } from "../../../platform/api/pagination";
import type { FoundationCatalogPage, FoundationRequestPage, OfferingAccessRequest, FoundationListQuery, ProviderOrderStatistics } from "./types";

export function createProviderOfferingsClient(baseURL = "") {
  const request = <T>(path: string, options: RequestOptions = {}) => requestJSON<T>(baseURL, `/api/provider/v1/offering${path}`, { ...options, credentials: "include" });
  return {
    listOrderStatistics: (providerID: string, signal?: AbortSignal) => {
      const query = new URLSearchParams({ provider_id: providerID });
      return request<ProviderOrderStatistics>(`/order-statistics?${query}`, { signal });
    },
    listOperatorOfferings: (providerID: string, signal?: AbortSignal) => collectPages(async (cursor) => {
      const query = new URLSearchParams({ provider_id: providerID, limit: "100", ...(cursor ? { cursor } : {}) });
      const page = await request<FoundationCatalogPage>(`/operator-offerings?${query}`, { signal });
      return { items: page.offerings, nextCursor: page.next_cursor };
    }, signal),
    listProviderOfferingAccess: (providerID: string, params: FoundationListQuery = {}, signal?: AbortSignal) => {
      const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== undefined).map(([key, value]) => [key, String(value)]));
      return request<FoundationRequestPage>(`/offering-access/${encodeURIComponent(providerID)}${query.size ? `?${query}` : ""}`, { signal });
    },
    requestProviderOfferingAccess: (providerID: string, slug: string, reason?: string) => request<OfferingAccessRequest>(`/operator-offerings/${encodeURIComponent(slug)}/request`, { method: "POST", body: { provider_id: providerID, ...(reason ? { reason } : {}) } }),
    setProviderOfferingAccess: (providerID: string, slug: string, enabled: boolean) => request<OfferingAccessRequest>(`/offering-access/${encodeURIComponent(providerID)}/${encodeURIComponent(slug)}`, { method: "PATCH", body: { enabled } })
  };
}
export const providerOfferingsClient = createProviderOfferingsClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
