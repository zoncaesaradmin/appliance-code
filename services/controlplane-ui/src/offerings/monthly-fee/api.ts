import type { components, operations } from "../../openapi-types";
import { requestJSON, type RequestOptions } from "../../platform/api/transport";

export type Bill = components["schemas"]["MonthlyFeeBill"];
export type BillingView = components["schemas"]["MonthlyFeeProviderView"];
type IssueInput = operations["issueMonthlyBills"]["requestBody"]["content"]["application/json"];
type PaymentInput = operations["recordMonthlyBillPayment"]["requestBody"]["content"]["application/json"];

const baseURL = import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "";

function billing<T>(audience: "customer" | "provider", params: Record<string, string>, options: RequestOptions = {}) {
  return requestJSON<T>(baseURL, `/api/${audience}/v1/applications/monthly-fee/bills?${new URLSearchParams(params)}`, { ...options, credentials: "include" });
}

export const monthlyFee = {
  bills: (cursor: number | undefined, signal?: AbortSignal) =>
    billing<components["schemas"]["MonthlyFeeCustomerPage"]>("customer", cursor ? { cursor: String(cursor) } : {}, { signal }),
  provider: (provider: string, zone: string, month: string, signal: AbortSignal) =>
    billing<BillingView>("provider", zone ? { provider_id: provider, zonity_id: zone, month } : { provider_id: provider }, { signal }),
  issue: (provider: string, body: IssueInput) => billing<void>("provider", { provider_id: provider }, { method: "POST", body }),
  record: (provider: string, body: PaymentInput) => billing<void>("provider", { provider_id: provider }, { method: "PATCH", body })
};
