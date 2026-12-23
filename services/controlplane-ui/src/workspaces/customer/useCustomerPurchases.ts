import { ApiError } from "../../platform/api/transport";
import { useResource } from "../../platform/useResource";
import { commerceAPI, type OrderPage } from "../commerce/api";
import { customerResources } from "./resources";

export function useCustomerPurchases(deliveryUpdates = false) {
  return useResource(async (signal: AbortSignal): Promise<OrderPage | null> => {
    try {
      return await (deliveryUpdates ? commerceAPI.deliveryUpdates : commerceAPI.activity)("", signal);
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) return null;
      throw error;
    }
  }, { key: deliveryUpdates ? [...customerResources.orders, "delivery-updates"] : customerResources.orders, staleTime: deliveryUpdates ? 0 : 10_000 });
}
