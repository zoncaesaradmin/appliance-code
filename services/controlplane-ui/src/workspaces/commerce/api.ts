import { ApiError, requestJSON, type RequestOptions } from "../../platform/api/transport";
import { collectPages } from "../../platform/api/pagination";
import type { components, operations } from "../../openapi-types";

export type MenuItem = {
  id: string; product_id: string; name: string; description: string; variant: string;
  provider_id: string; offering_slug: string; price_minor: number; currency: string;
  base_price_minor?: number; customer_adjustment_minor?: number;
  published: boolean; version: number; zonities?: string[]; has_coverage?: boolean;
};
export type MenuProductUpdate = components["schemas"]["ProviderMenuProductUpdate"];
export type MenuPricingScope = operations["getProviderMenuPricing"]["parameters"]["query"];
type MenuPricing = operations["getProviderMenuPricing"]["responses"][200]["content"]["application/json"];
export type ZonityPriceOverride = components["schemas"]["ProviderZonityPriceOverride"];
type ZonityPricePage = operations["listProviderMenuZonityPrices"]["responses"][200]["content"]["application/json"];
type WaterKhata = components["schemas"]["WaterKhataStatement"];
type WaterPayment = operations["recordProviderWaterKhataPayment"]["requestBody"]["content"]["application/json"];
export type Zonity = components["schemas"]["OfferingZonityOption"];
export type WaterSchedule = components["schemas"]["WaterSchedule"];
export type WaterWindow = components["schemas"]["WaterWindow"];
export type WaterAvailability = components["schemas"]["WaterAvailability"];
export type WaterDay = components["schemas"]["WaterDeliveryDay"];
export type Menu = components["schemas"]["OfferingMenuSummary"];
export type MenuPage = { menus: Menu[]; items: MenuItem[]; next_cursor?: string; next_item?: string };
export type CartLine = MenuItem & { quantity: number; available: boolean };
export type CartGroup = components["schemas"]["OfferingCartGroup"];
export type Cart = { version: number; lines: CartLine[]; groups: CartGroup[] };
export type DeliveredLine = { line_number: number; quantity: number };
export type Order = {
  id: string; purchase_id: string; provider_id: string; provider_name?: string; geo_zone_id: string; offering_slug: string; offering_name: string;
  status: string; fulfillment_details: string; currency: string; total_minor: number; created_at: string;
  feedback?: { rating?: number; not_served: boolean; comment: string };
  delivered_total_minor?: number;
  water_delivery?: WaterWindow;
  delivery_change?: { previous: WaterWindow; changed_at: string };
  lines: { line_number: number; offering_name: string; quantity: number; unit_price_minor: number; line_total_minor: number; ordered_quantity?: number; delivered_quantity?: number }[];
};
export type WorkFilters = { offering: string; status: string; run?: WaterWindow & { zone: string; name: string } };
export type OrderPage = { orders: Order[]; next_cursor?: string; summary?: { total: number; in_progress: number; completed: number } };

const base = import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "";
function call<T>(audience: "provider" | "customer", path: string, params: Record<string, string> = {}, options: RequestOptions = {}) {
  const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== "")).toString();
  const prefix = audience === "provider" ? "/api/provider/v1/offering" : "/api/offering/v1";
  return requestJSON<T>(base, `${prefix}/${path}${query ? `?${query}` : ""}`, { ...options, credentials: "include" });
}
export const commerceAPI = {
  menus: (zone: string, slug = "", cursor = "", signal?: AbortSignal) => call<MenuPage>("customer", "menus", { geo_zone_id: zone, offering_slug: slug, cursor }, { signal }),
  menu: (zone: string, slug: string, provider: string, itemCursor = "", signal?: AbortSignal) => call<MenuPage>("customer", "menus", { geo_zone_id: zone, offering_slug: slug, provider_id: provider, item_cursor: itemCursor }, { signal }),
  cart: (zone: string, signal?: AbortSignal) => call<Cart>("customer", "cart", { geo_zone_id: zone }, { signal }),
  quantity: (zone: string, item: string, quantity: number, version: number) => call<void>("customer", "cart", {}, { method: "PUT", body: { geo_zone_id: zone, item_id: item, quantity, version } }),
  checkout: (zone: string, group: CartGroup, key: string, details: string) => call<{ id: string }>("customer", "purchases", {}, {
    method: "POST", idempotencyKey: key, body: { geo_zone_id: zone, provider_id: group.provider_id, currency: group.currency, quote: group.quote, fulfillment_details: details }
  }),
  saveFeedback: (body: operations["saveCustomerOrderFeedback"]["requestBody"]["content"]["application/json"]) => call<void>("customer", "purchases", {}, { method: "PATCH", body }),
  activity: (cursor = "", signal?: AbortSignal) => call<OrderPage>("customer", "purchases", { cursor }, { signal }),
  advertisements: (zone: string, signal?: AbortSignal) => call<components["schemas"]["CustomerAdvertisementPage"]>("customer", "advertisements", { geo_zone_id: zone }, { signal }),
  deliveryUpdates: (cursor = "", signal?: AbortSignal) => call<OrderPage>("customer", "purchases", { cursor, delivery_updates: "true" }, { signal }),
  cancelChangedDelivery: (order: string) => call<void>("customer", `orders/${encodeURIComponent(order)}`, {}, {
    method: "PATCH", body: { status: "cancelled" }
  }),
  providerMenu: (provider: string, slug: string, signal?: AbortSignal) => collectPages(async cursor => {
    try {
      const page = await call<{ items: MenuItem[]; next_cursor?: string }>("provider", "menu-items", { provider_id: provider, offering_slug: slug, cursor: cursor ?? "" }, { signal });
      return { items: page.items, nextCursor: page.next_cursor };
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) throw new ApiError(error.status, "This menu is unavailable.", error.code, error.requestId);
      throw error;
    }
  }, signal),
  nearbyZonities: (provider: string, offset: number, selected: string[], signal?: AbortSignal) => call<components["schemas"]["OfferingZonityPage"]>("provider", "menu-zonities", { provider_id: provider, nearby: "true", offset: String(offset), selected: selected.join(",") }, { signal }),
  pricingZonities: (provider: string, item: string, offset: number, signal?: AbortSignal) =>
    call<components["schemas"]["OfferingZonityPage"]>("provider", "menu-zonities", { provider_id: provider, item_id: item, offset: String(offset) }, { signal }),
  zonityPriceOverrides: (provider: string, item: string, signal: AbortSignal) => collectPages(async cursor => {
    const page = await call<ZonityPricePage>("provider", "menu-zonity-prices", { provider_id: provider, item_id: item, cursor: cursor ?? "" }, { signal });
    return { items: page.overrides, nextCursor: page.next_cursor };
  }, signal),
  pricingCustomers: (provider: string, signal: AbortSignal) =>
    call<operations["listProviderPricingCustomers"]["responses"][200]["content"]["application/json"]>("provider", "pricing-customers", { provider_id: provider }, { signal }),
  menuPricing: (scope: MenuPricingScope, signal: AbortSignal) => call<MenuPricing>("provider", "menu-pricing", scope, { signal }),
  saveMenuPricing: (scope: MenuPricingScope, amount_minor: number | null) => call<void>("provider", "menu-pricing", {}, { method: "PUT", body: { ...scope, amount_minor } }),
  waterKhata: (provider: string, order: string, month: string, signal: AbortSignal) => call<WaterKhata>("provider", "water-khata", { provider_id: provider, order_id: order, month }, { signal }),
  recordWaterPayment: (body: WaterPayment, idempotencyKey: string) => call<void>("provider", "water-khata", {}, { method: "POST", body, idempotencyKey }),
  providerZonityCoverage: (provider: string, signal: AbortSignal) => call<components["schemas"]["ProviderZonityCoverage"]>("provider", "zonity-coverage", { provider_id: provider }, { signal }),
  setProviderZonityCoverage: (body: operations["setProviderZonityCoverage"]["requestBody"]["content"]["application/json"]) => call<void>("provider", "zonity-coverage", {}, { method: "PUT", body }),
  saveItem: (input: MenuItem) => call<MenuItem>("provider", "menu-items", {}, { method: "POST", body: input }),
  saveProduct: (input: MenuProductUpdate) => call<{ items: MenuItem[] }>("provider", "menu-products", {}, { method: "POST", body: input }),
  deleteProduct: (provider: string, slug: string, product: string) => call<void>("provider", "menu-products", {}, { method: "DELETE", body: { provider_id: provider, offering_slug: slug, product_id: product } }),
  waterSchedule: (provider: string, zone: string, timeZone: string, signal?: AbortSignal) =>
    call<WaterSchedule>("provider", "water-schedule", { provider_id: provider, zonity_id: zone, time_zone: timeZone }, { signal }),
  saveWaterSchedule: (provider: string, zone: string, body: WaterSchedule) => call<WaterSchedule>("provider", "water-schedule", { provider_id: provider, zonity_id: zone }, { method: "PUT", body }),
  waterDeliveryDay: (provider: string, date: string, timeZone: string, signal?: AbortSignal) =>
    call<WaterDay>("provider", "water-delivery-day", { provider_id: provider, date, time_zone: timeZone }, { signal }),
  changeWaterDayWindow: (provider: string, date: string, timeZone: string, body: operations["changeProviderWaterDayWindow"]["requestBody"]["content"]["application/json"]) =>
    call<void>("provider", "water-delivery-day", { provider_id: provider, date, time_zone: timeZone }, { method: "PATCH", body }),
  work: (provider: string, filters: WorkFilters, cursor = "", signal?: AbortSignal) => call<OrderPage>("provider", "work", {
    provider_id: provider, offering_slug: filters.offering, status: filters.status, cursor,
    run_zone: filters.run?.zone ?? "", run_start: filters.run?.start ?? "", run_end: filters.run?.end ?? ""
  }, { signal }),
  setStatus: (provider: string, item: Order, next: string, delivered?: DeliveredLine[]) => call<void>("provider", "work", {}, {
    method: "PATCH", body: { provider_id: provider, order_id: item.id, status: item.status, next_status: next, delivered_lines: delivered }
  })
};
export function money(amount: number, currency: string) {
  const format = new Intl.NumberFormat(undefined, { style: "currency", currency });
  return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
}

export function currencyScale(currency: string) {
  return 10 ** (new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2);
}

export function minorAmount(value: number, scale: number) {
  const minor = Math.round(value * scale);
  if (!Number.isSafeInteger(minor) || minor / scale !== value) throw new Error("Enter a valid amount.");
  return minor;
}
