import { randomUUID } from "node:crypto";

import { zone } from "./community.mjs";
export const provider = { id: "22222222222222222222222222222223", name: "Greenwood Waters", active: true, provider_type: "external" };
const offering = { slug: "water-can", name: "Water Can", menu_enabled: true, enabled: true,
  participation: { status: "approved", enabled: true } };
const item = { id: "water-can-25l", product_id: "water-can-refill", provider_id: provider.id,
  offering_slug: offering.slug, name: "Drinking water can", description: "", variant: "25 Litre",
  currency: "INR", price_minor: 4000, published: true, version: 1 };

export const date = "2030-01-07";
const now = date + "T00:00:00Z";
const windows = [
  { start: date + "T07:00:00Z", end: date + "T09:00:00Z" },
  { start: date + "T15:00:00Z", end: date + "T17:00:00Z" },
];

export function waterCanScenario(initialCase = "water-can") {
  const state = { quantity: 0, version: 1, orders: [], receipts: new Map(), disabled: new Set() };
  if (initialCase === "no-slot") windows.forEach(window => state.disabled.add(window.start));

  const availability = () => {
    const open = windows.filter(window => !state.disabled.has(window.start));
    return { state: open.length ? "available" : "no_windows", windows: open };
  };
  const menu = () => ({
    provider_id: provider.id, provider_name: provider.name,
    offering_slug: offering.slug, name: offering.name, water_delivery: availability(),
  });
  const quote = () => "pilot-quote-" + state.version;
  const activity = orders => ({ orders, summary: {
    total: orders.length,
    in_progress: orders.filter(order => order.status === "submitted").length,
    completed: orders.filter(order => order.status === "cancelled").length,
  } });

  return new Map([
    ["GET /api/offering/v1/advertisements", (_input, _query, _headers, reply) =>
      reply(200, { geo_zone_id: zone.id, advertisements: [] })],
    ["GET /api/offering/v1/menus", (_input, query, _headers, reply) => {
      const slug = query.get("offering_slug");
      const supplier = query.get("provider_id");
      const matches = query.get("geo_zone_id") === zone.id && (!slug || slug === offering.slug) &&
        (!supplier || supplier === provider.id);
      return reply(200, { menus: matches ? [menu()] : [], items: matches && slug ? [item] : [] });
    }],
    ["GET /api/offering/v1/cart", (_input, _query, _headers, reply) => {
      const delivery = availability();
      const available = !!delivery.windows.length;
      return reply(200, {
        version: state.version,
        lines: state.quantity ? [{ ...item, quantity: state.quantity, available }] : [],
        groups: state.quantity ? [{
          provider_id: provider.id, provider_name: provider.name, currency: item.currency, available,
          total_minor: item.price_minor * state.quantity, quote: quote(), water_delivery: delivery,
        }] : [],
      });
    }],
    ["PUT /api/offering/v1/cart", (input, _query, _headers, reply) => {
      if (input.geo_zone_id !== zone.id || input.item_id !== item.id || input.version !== state.version ||
          !Number.isSafeInteger(input.quantity) || input.quantity < 0) {
        return reply(409, { title: "This cart changed." });
      }
      state.quantity = input.quantity;
      state.version++;
      return reply(204);
    }],
    ["POST /api/offering/v1/purchases", (input, _query, headers, reply) => {
      const key = headers["idempotency-key"];
      if (key && state.receipts.has(key)) return reply(201, state.receipts.get(key));
      const [window] = availability().windows;
      if (!key || !window || !state.quantity || input.geo_zone_id !== zone.id ||
          input.provider_id !== provider.id || input.currency !== item.currency || input.quote !== quote()) {
        return reply(409, { title: "Delivery or cart details changed." });
      }
      const total = item.price_minor * state.quantity;
      const purchase = { id: randomUUID().replaceAll("-", "") };
      state.orders.unshift({
        id: randomUUID().replaceAll("-", ""), purchase_id: purchase.id, provider_id: provider.id,
        provider_name: provider.name, geo_zone_id: zone.id, offering_slug: offering.slug,
        offering_name: offering.name, status: "submitted", fulfillment_details: input.fulfillment_details ?? "",
        currency: item.currency, total_minor: total, created_at: now, water_delivery: window,
        lines: [{ line_number: 1, offering_id: item.id, offering_name: item.name, quantity: state.quantity,
          unit_price_minor: item.price_minor, line_total_minor: total }],
      });
      state.receipts.set(key, purchase);
      state.quantity = 0;
      state.version++;
      return reply(201, purchase);
    }],
    ["GET /api/offering/v1/purchases", (_input, query, _headers, reply) =>
      reply(200, activity(state.orders.filter(order => !query.has("delivery_updates") || order.delivery_change)))],
    ["PATCH /api/offering/v1/orders/{orderID}", (input, _query, _headers, reply, orderID) => {
      const order = state.orders.find(row => row.id === orderID);
      if (!order || !order.delivery_change || order.status !== "submitted" || input.status !== "cancelled") {
        return reply(409, { title: "This order cannot be cancelled." });
      }
      order.status = "cancelled";
      return reply(204);
    }],
    ["GET /api/provider/v1/offering/operator-offerings", (_input, _query, _headers, reply) =>
      reply(200, { offerings: [offering] })],
    ["GET /api/provider/v1/offering/order-statistics", (_input, _query, _headers, reply) =>
      reply(200, { commerce_enabled: true, reporting_time_zone: "UTC", offerings: [] })],
    ["GET /api/provider/v1/offering/work", (_input, query, _headers, reply) => {
      const run = query.get("run_start");
      const status = query.get("status");
      return reply(200, activity(state.orders.filter(order =>
        (!run || order.water_delivery?.start === run) &&
        (!status || order.status === status || (status === "open" && order.status === "submitted")))));
    }],
    ["GET /api/provider/v1/offering/water-delivery-day", (_input, query, _headers, reply) => reply(200, {
      date: query.get("date"),
      runs: query.get("date") === date ? windows.map(window => {
        const orders = state.orders.filter(order => order.water_delivery?.start === window.start && order.status === "submitted");
        const skipped = state.disabled.has(window.start);
        return { ...window, zonity: zone, scheduled: !skipped, skipped, can_change: true,
          orders: orders.length, open_orders: orders.length, cans: orders.reduce((total, order) => total + order.lines[0].quantity, 0) };
      }) : [],
    })],
    ["PATCH /api/provider/v1/offering/water-delivery-day", (input, query, _headers, reply) => {
      const window = windows.find(row => row.start === input.start && row.end === input.end);
      if (!window || input.zonity_id !== zone.id || query.get("date") !== date || typeof input.enabled !== "boolean") {
        return reply(409, { title: "This window changed." });
      }
      if (input.enabled) {
        state.disabled.delete(window.start);
      } else {
        state.disabled.add(window.start);
        const next = availability().windows.find(row => row.start > window.start);
        for (const order of state.orders) {
          if (order.status !== "submitted" || order.water_delivery?.start !== window.start) continue;
          order.delivery_change = { previous: window, changed_at: now };
          order.water_delivery = next;
        }
      }
      state.version++;
      return reply(204);
    }],
  ]);
}
