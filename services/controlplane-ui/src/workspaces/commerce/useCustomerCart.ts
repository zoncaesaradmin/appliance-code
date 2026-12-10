import { ApiError } from "../../platform/api/transport";
import { useResource } from "../../platform/useResource";
import { commerceAPI } from "./api";

/** The workspace shortcut, menu and checkout share one cart per selected zonity. */
export function useCustomerCart(zone: string, account: string) {
  return useResource(async signal => {
    try { return await commerceAPI.cart(zone, signal); }
    catch (error) {
      if (error instanceof ApiError && error.status === 404) return null;
      throw error;
    }
  }, { key: ["customer", "cart", account, zone] });
}
