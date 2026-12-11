import type { components, operations } from "../../../openapi-types";

// Wire DTOs come from the authoritative OpenAPI contract; feature state stays local.
export type EligibleProviderZonities = operations["listEligibleProviderZonities"]["responses"][200]["content"]["application/json"];
export type ProviderSummary = components["schemas"]["ProviderSummary"];
export type ProviderContext = components["schemas"]["ProviderContext"];
export type ProviderSettings = components["schemas"]["ProviderSettings"];
export type ProviderZonitySearch = components["schemas"]["ProviderZonitySearch"];
export type ProviderMembership = components["schemas"]["ProviderMembership"];
export type OfferingOrderStatistics = components["schemas"]["OfferingOrderStatistics"];
export type ProviderOrderStatistics = operations["listProviderOrderStatistics"]["responses"][200]["content"]["application/json"];
export type {
  CatalogOffering,
  OfferingAccessRequest,
  FoundationCatalogPage,
  FoundationRequestPage,
  FoundationListQuery
} from "../../../offerings/contracts";
export type BusinessTool = components["schemas"]["BusinessTool"];
export type ProviderTool = components["schemas"]["ProviderTool"];
export type CreateProviderRequest = operations["createProviderProfile"]["requestBody"]["content"]["application/json"];
export type CreateInternalProviderRequest = operations["createInternalProvider"]["requestBody"]["content"]["application/json"];
export type UpdateProviderRequest = operations["updateProviderProfile"]["requestBody"]["content"]["application/json"];
export type AddProviderMemberRequest = operations["addProviderMember"]["requestBody"]["content"]["application/json"];
export type SetProviderToolRequest = operations["setProviderTool"]["requestBody"]["content"]["application/json"];
