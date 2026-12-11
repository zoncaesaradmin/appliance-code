import { ApiError } from "../../platform/api/transport";
import { useResource } from "../../platform/useResource";
import { commerceAPI, type OrderPage } from "../commerce/api";
import { customerResources } from "./resources";

async function loadPurchases(signal: AbortSignal): Promise<OrderPage | null> {
  try {
    return await commerceAPI.activity("", signal);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

export function useCustomerPurchases() {
  return useResource(loadPurchases, { key: customerResources.orders, staleTime: 10_000 });
}
