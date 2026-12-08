import type { components, operations } from "../openapi-types";

export type CatalogOffering = components["schemas"]["CatalogOffering"];
export type OfferingAccessRequest = components["schemas"]["OfferingAccessRequest"];
export type FoundationCatalogPage = components["schemas"]["FoundationCatalogPage"];
export type FoundationRequestPage = components["schemas"]["FoundationRequestPage"];
export type FoundationListQuery = Omit<
  NonNullable<operations["listProviderOperatorOfferings"]["parameters"]["query"]>,
  "provider_id"
>;
