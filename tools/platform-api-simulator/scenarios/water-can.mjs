import { randomUUID } from "node:crypto";

import { zone, personas } from "./community.mjs";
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
  const state = { quantity: 0, version: 1, orders: [], receipts: new Map(), disabled: new Set(), canMovements: new Map(), payments: new Map() };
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
  const currentMonth = date.slice(0, 7);
  const inventory = () => {
    const movements = [...state.canMovements.values()];
    const opening = movements.reduce((total, movement) => total + movement.opening, 0);
    const delivered = movements.reduce((total, movement) => total + movement.delivered, 0);
    const returned = movements.reduce((total, movement) => total + movement.returned, 0);
    return { provider_id: provider.id, provider_name: provider.name, tracked: !!movements.length,
      opening_cans: opening, delivered_cans: delivered, returned_cans: returned, cans_with_customer: opening + delivered - returned };
  };
  const activity = orders => ({ orders: orders.map(order => ({ ...order, can_balance: {
    tracked: inventory().tracked, cans_with_customer: inventory().cans_with_customer
  } })), summary: {
    total: orders.length,
    in_progress: orders.filter(order => order.status === "submitted").length,
    completed: orders.filter(order => order.status === "fulfilled").length,
  } });
  const canMovement = (key, order, delivered, returned = 0, opening) => {
    if (!Number.isInteger(returned) || returned < 0 || returned > 50000 ||
        (opening !== undefined && (!Number.isInteger(opening) || opening < 0 || opening > 50000))) return 400;
    const movement = { order: order.id, delivered, returned, opening: opening ?? 0 };
    const prior = state.canMovements.get(key);
    if (prior) return JSON.stringify(prior) === JSON.stringify(movement) ? 204 : 409;
    const balance = inventory();
    if ((balance.tracked && opening !== undefined) || returned > balance.cans_with_customer + delivered + (opening ?? 0)) return 409;
    state.canMovements.set(key, movement);
    return 204;
  };
  const monthlyKhata = month => {
    const fulfilled = state.orders.filter(order => order.status === "fulfilled");
    const charges = fulfilled.reduce((total, order) => total + order.delivered_total_minor, 0);
    const payments = [...state.payments.values()].reduce((total, payment) => total + payment.amount_minor, 0);
    const available = month === currentMonth;
    const account = { provider_id: provider.id, provider_name: provider.name, currency: item.currency, cans: available ? inventory().delivered_cans : 0,
      opening_minor: 0, charges_minor: available ? charges : 0, payments_minor: available ? payments : 0, balance_minor: available ? charges - payments : 0 };
    const cans = available ? inventory() : { ...inventory(), tracked: false, opening_cans: 0, delivered_cans: 0, returned_cans: 0, cans_with_customer: 0 };
    return { account, cans, fulfilled, available };
  };
  const validMonth = month => /^\d{4}-(0[1-9]|1[0-2])$/.test(month) && month > "0000-12" && month <= currentMonth;
  const khata = (query, reply, scoped) => {
    const month = query.get("month") || currentMonth;
    if (!validMonth(month)) return reply(400, { title: "Invalid month." });
    const { account, cans, fulfilled, available } = monthlyKhata(month);
    return reply(200, { payments_enabled: true, month, current_month: currentMonth, accounts: scoped || (available && fulfilled.length) ? [account] : [],
      can_inventory: scoped || (available && cans.tracked) ? [cans] : [] });
  };

  const routes = new Map([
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
    ["GET /api/offering/v1/water-khata", (_input, query, _headers, reply) => khata(query, reply, false)],
    ["GET /api/provider/v1/offering/water-khata", (_input, query, _headers, reply) =>
      query.get("provider_id") !== provider.id || !state.orders.some(order => order.id === query.get("order_id"))
        ? reply(404, { title: "Order not found." }) : khata(query, reply, true)],
    ["GET /api/provider/v1/offering/water-khata/overview", (_input, query, _headers, reply) => {
      if (query.get("provider_id") !== provider.id) return reply(403, { title: "Access denied." });
      const month = query.get("month") || currentMonth;
      const offset = Number(query.get("offset") || 0);
      const search = (query.get("q") || "").trim().toLowerCase();
      if (!validMonth(month) || !Number.isInteger(offset) || offset < 0 || offset > 1000000 || search.length > 128) return reply(400, { title: "Invalid request." });
      const { account, cans, fulfilled, available } = monthlyKhata(month);
      const { provider_id: _providerID, provider_name: _providerName, ...totals } = account;
      const { provider_id: _canProvider, provider_name: _canName, ...canInventory } = cans;
      const order = state.orders[0];
      const customer = order && available && (fulfilled.length || cans.tracked) ? {
        order_id: order.id, order_reference: order.purchase_id || order.id, fulfillment_details: order.fulfillment_details,
        accounts: fulfilled.length ? [{ ...totals, order_id: order.id }] : [], can_inventory: canInventory
      } : null;
      const matches = customer && (!search || customer.fulfillment_details.toLowerCase().includes(search) || customer.order_reference.toLowerCase().includes(search.replace(/^order /, "")));
      return reply(200, { month, current_month: currentMonth, customer_count: customer ? 1 : 0, matching_customers: matches ? 1 : 0,
        totals: available && fulfilled.length ? [totals] : [], can_inventory: canInventory,
        items: available && totals.cans ? [{ item_id: item.id, name: item.name, currency: item.currency, cans: totals.cans, charges_minor: totals.charges_minor }] : [],
        customers: matches && offset === 0 ? [customer] : [] });
    }],
    ["POST /api/provider/v1/offering/water-khata", (input, _query, headers, reply) => {
      const order = state.orders.find(row => row.id === input.order_id && input.provider_id === provider.id);
      if (!order) return reply(404, { title: "Order not found." });
      const key = headers["idempotency-key"];
      if (!key || !Number.isSafeInteger(input.amount_minor) || input.amount_minor <= 0) return reply(400, { title: "Invalid payment." });
      const payment = { amount_minor: input.amount_minor, reference: input.reference || "" };
      const prior = state.payments.get(key);
      if (prior) return JSON.stringify(prior) === JSON.stringify(payment) ? reply(204) : reply(409, { title: "Payment changed." });
      if (payment.amount_minor > monthlyKhata(currentMonth).account.balance_minor) return reply(409, { title: "Payment exceeds the balance." });
      state.payments.set(key, payment);
      return reply(204);
    }],
    ["PATCH /api/provider/v1/offering/water-khata", (input, _query, headers, reply) => {
      const order = state.orders.find(order => order.id === input.order_id && input.provider_id === provider.id);
      if (!order) return reply(404, { title: "Order not found." });
      const key = headers["idempotency-key"];
      if (!key || !Number.isInteger(input.empty_cans_returned) || input.empty_cans_returned < 1) return reply(400, { title: "Invalid return." });
      const status = canMovement("return:" + key, order, 0, input.empty_cans_returned, input.opening_cans);
      return status === 204 ? reply(status) : reply(status, { title: "Can inventory changed." });
    }],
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
        (!status || order.status === status || (status === "open" && ["submitted", "accepted"].includes(order.status))))));
    }],
    ["PATCH /api/provider/v1/offering/work", (input, _query, _headers, reply) => {
      const order = state.orders.find(order => order.id === input.order_id && input.provider_id === provider.id);
      if (!order) return reply(404, { title: "Order not found." });
      if (input.next_status === "fulfilled" && input.status === "accepted" && ["accepted", "fulfilled"].includes(order.status)) {
        const line = input.delivered_lines?.[0];
        if (input.delivered_lines?.length !== 1 || line?.line_number !== 1 || !Number.isInteger(line.quantity) || line.quantity < 1 || line.quantity > 1000) return reply(400, { title: "Invalid delivery." });
        const status = canMovement("delivery:" + order.id, order, line.quantity, input.empty_cans_returned, input.opening_cans);
        if (status !== 204) return reply(status, { title: "Can inventory changed." });
        order.lines[0].ordered_quantity ??= order.lines[0].quantity;
        order.lines[0].quantity = order.lines[0].delivered_quantity = line.quantity;
        order.lines[0].line_total_minor = line.quantity * item.price_minor;
        order.total_minor = order.delivered_total_minor = order.lines[0].line_total_minor;
        order.empty_cans_returned = input.empty_cans_returned ?? 0;
        order.status = "fulfilled";
        return reply(204);
      }
      if (order.status !== input.status || !(["accepted", "declined"].includes(input.next_status) && order.status === "submitted" || input.next_status === "cancelled" && order.status === "accepted")) return reply(409, { title: "Order changed." });
      order.status = input.next_status;
      return reply(204);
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
  routes.paymentContext=(input,persona)=>{
    if(input.provider_id!==provider.id || (persona.audience==="provider"&&!state.orders.some(o=>o.id===input.order_id)))return;
    return {payee_kind:"provider",payee_id:provider.id,app:"water-can",business_ref:"INR",customer_id:personas.customer.user,purpose:"Water Can balance",payee_name:provider.name,due_minor:Math.max(0,monthlyKhata(currentMonth).account.balance_minor),partial:true};
  };
  routes.applyPayment=r=>{if(state.payments.has(r.id))return true;if(r.amount_minor>monthlyKhata(currentMonth).account.balance_minor)return false;state.payments.set(r.id,{amount_minor:r.amount_minor,reference:r.reference||""});return true;};
  routes.reversePayment=r=>state.payments.delete(r.id);
  return routes;
}
