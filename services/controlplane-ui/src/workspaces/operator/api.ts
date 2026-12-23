import { requestBlobWithSession, requestWithSession } from "../../platform/api/session";
import type { RequestOptions } from "../../platform/api/transport";
import type { CatalogOffering, OfferingAccessRequest, FoundationCatalogPage, FoundationRequestPage, FoundationListQuery, ProviderType } from "../../offerings/contracts";
import type { components, operations } from "../../openapi-types";
import { collectPages } from "../../platform/api/pagination";

type ProviderSummary = components["schemas"]["ProviderSummary"];
export type OperatorZonityAdministrator = components["schemas"]["OperatorZonityAdministrator"];
type OperatorZonityAdministratorPage = components["schemas"]["OperatorZonityAdministratorPage"];
type AssignZonityAdministrator = operations["assignOperatorZonityAdministrator"]["requestBody"]["content"]["application/json"];

export type OperatorCatalogOffering = CatalogOffering & { provider_type: ProviderType };
type OperatorCatalogPage = Omit<FoundationCatalogPage, "offerings"> & { offerings: OperatorCatalogOffering[] };
export type CatalogUpdate = operations["updateOfferingCatalog"]["requestBody"]["content"]["application/json"]["offerings"][number] & { provider_type: ProviderType };
export type ReviewOfferingAccess = operations["reviewOperatorOfferingAccessRequest"]["requestBody"]["content"]["application/json"];

export function createOperatorClient(baseURL = "") {
  const request = <T>(path: string, options: RequestOptions = {}) => requestWithSession<T>(baseURL, `/api/v1/operator${path}`, options);
  return {
    getOverview: (signal?: AbortSignal) => request<components["schemas"]["OperatorOverview"]>("/overview", { signal }),
    listOperatorProviders: async (signal?: AbortSignal) => (await request<{ providers: ProviderSummary[] }>("/providers", { signal })).providers,
    listZonityAdministrators: (term: string, offset: number, signal?: AbortSignal) => {
      const query = new URLSearchParams({ q: term, offset: String(offset) });
      return request<OperatorZonityAdministratorPage>(`/providers/zonity-administrators?${query}`, { signal });
    },
    assignZonityAdministrator: (body: AssignZonityAdministrator) => request<OperatorZonityAdministrator>(
      "/providers/zonity-administrators", { method: "PUT", body }),
    listOfferingCatalog: (signal?: AbortSignal) => collectPages(async (cursor) => {
      const page = await request<OperatorCatalogPage>(`/offerings?${new URLSearchParams({ limit: "100", ...(cursor ? { cursor } : {}) })}`, { signal });
      return { items: page.offerings, nextCursor: page.next_cursor };
    }, signal),
    updateOfferingCatalog: async (offerings: CatalogUpdate[]) => (await request<OperatorCatalogPage>("/offerings", { method: "PUT", body: { offerings } })).offerings,
    listOperatorOfferingAccessRequests: (params: FoundationListQuery = {}, signal?: AbortSignal) => {
      const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== undefined).map(([key, value]) => [key, String(value)]));
      return request<FoundationRequestPage>(`/offering-access-requests${query.size ? `?${query}` : ""}`, { signal });
    },
    reviewOperatorOfferingAccessRequest: (requestID: string, body: ReviewOfferingAccess) => request<OfferingAccessRequest>(`/offering-access-requests/${encodeURIComponent(requestID)}`, { method: "POST", body }),
    listAdvertisements: (signal?: AbortSignal) => request<components["schemas"]["OperatorAdvertisementPage"]>("/advertisements", { signal }),
    advertisementImage: (id: string, signal: AbortSignal) =>
      requestBlobWithSession(baseURL, `/api/v1/operator/advertisements/${encodeURIComponent(id)}/image`, { signal }),
    createAdvertisement: (body: components["schemas"]["OperatorAdvertisementCreate"]) => request<components["schemas"]["OperatorAdvertisement"]>("/advertisements", { method: "POST", body }),
    updateAdvertisement: (id: string, body: components["schemas"]["OperatorAdvertisementUpdate"]) => request<components["schemas"]["OperatorAdvertisement"]>(`/advertisements/${encodeURIComponent(id)}`, { method: "PATCH", body }),
    deleteAdvertisement: (id: string) => request<void>(`/advertisements/${encodeURIComponent(id)}`, { method: "DELETE" }),
    replaceAdvertisementImage: (id: string, image: Blob) => request<components["schemas"]["OperatorAdvertisement"]>(`/advertisements/${encodeURIComponent(id)}/image`, {
      method: "PUT", rawBody: image, contentType: image.type || "image/jpeg"
    }),
    listZonityAdvertisements: (zonityID: string, signal?: AbortSignal) => request<components["schemas"]["OperatorZonityAdvertisementSet"]>(`/zonities/${encodeURIComponent(zonityID)}/advertisements`, { signal }),
    replaceZonityAdvertisements: (zonityID: string, body: components["schemas"]["OperatorZonityAdvertisementChange"]) => request<components["schemas"]["OperatorZonityAdvertisementSet"]>(`/zonities/${encodeURIComponent(zonityID)}/advertisements`, { method: "PUT", body })
  };
}
export const operatorClient = createOperatorClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
