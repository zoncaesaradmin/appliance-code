import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { playwright } from "./playwright.mjs";
import { compose, exchangeValidator } from "../../scripts/api-contract/lib.mjs";

const [mode, origin] = process.argv.slice(2);
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.ok(["integrated", "ui-only", "app-only"].includes(mode));
const { chromium, expect, request } = playwright();
const validate = exchangeValidator(compose());
const metadata = await fetch(origin + "/_pilot").then(response => response.json());
assert.equal(metadata.ui, mode !== "app-only");
assert.deepEqual([...metadata.apps].sort(), mode === "ui-only" ? [] : ["bills", "water-can"]);
const zone = "pilot-zonity";
const bills = "/api/customer/v1/applications/bills/bills";
const officeBills = "/api/provider/v1/applications/bills";
const month = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata", year: "numeric", month: "2-digit" })
  .formatToParts(new Date()).filter(part => part.type !== "literal");
const billingMonth = month.find(part => part.type === "year").value + "-" + month.find(part => part.type === "month").value;
const contexts = [];
const operations = new Set();

async function call(context, method, path, status, data, headers, checkContract = false) {
  const result = await context.fetch(path, { method, data, headers, maxRedirects: 0 });
  const body = await result.text();
  assert.equal(result.status(), status, `${method} ${path} → ${body.slice(0, 400)}`);
  if (checkContract) {
    operations.add(validate({ method, path, status,
      requestHeaders: { origin, ...(data && { "content-type": "application/json" }), ...headers },
      requestBody: data && JSON.stringify(data), responseHeaders: result.headers(), responseBody: body || undefined }));
  }
  return body && result.headers()["content-type"]?.includes("json") ? JSON.parse(body) : body;
}

async function context() {
  const ctx = await request.newContext({ baseURL: origin, extraHTTPHeaders: { Origin: origin } });
  contexts.push(ctx);
  return ctx;
}

async function signIn(ctx, audience, phone) {
  const base = "/api/" + audience + "/v1/auth";
  const { challenge_id } = await call(ctx, "POST", base + "/otp/challenges", 201, { phone }, undefined, true);
  await call(ctx, "POST", base + "/otp/verify", 200, { challenge_id, code: "123456" }, undefined, true);
  const status = await call(ctx, "GET", base + "/session", 200, undefined, undefined, true);
  assert.equal(status.authenticated, true);
  return status;
}

async function bookWater(customer, provider) {
  const [membership] = (await call(customer, "GET", "/api/app/v1/onboarding/memberships", 200)).memberships;
  assert.equal(membership.zone_id, zone);
  const list = await call(customer, "GET", `/api/offering/v1/menus?geo_zone_id=${zone}&offering_slug=water-can`, 200);
  const [menu] = list.menus;
  const [item] = list.items;
  const cart = "/api/offering/v1/cart";
  const { version } = await call(customer, "GET", cart, 200);
  await call(customer, "PUT", cart, 204, { geo_zone_id: zone, item_id: item.id, version, quantity: 1 });
  const { groups: [group] } = await call(customer, "GET", cart, 200);
  await call(customer, "POST", "/api/offering/v1/purchases", 201, {
    geo_zone_id: zone, provider_id: menu.provider_id, currency: item.currency, quote: group.quote,
  }, { "Idempotency-Key": randomUUID() });
  const day = `/api/provider/v1/offering/water-delivery-day?date=${metadata.date}`;
  const { runs: [first, second] } = await call(provider, "GET", day, 200);
  assert.equal(first.orders, 1);
  assert.equal(second.orders, 0);
  const receipt = async () => (await call(customer, "GET", "/api/offering/v1/purchases", 200)).orders[0];
  const order = await receipt();
  assert.equal(order.water_delivery.start, first.start);
  await call(provider, "PATCH", day, 204, { start: first.start, end: first.end, zonity_id: zone, enabled: false });
  const moved = await receipt();
  assert.equal(moved.id, order.id);
  assert.equal(moved.water_delivery.start, second.start);
  assert.equal(moved.delivery_change.previous.start, first.start);
  await call(customer, "PATCH", "/api/offering/v1/orders/" + order.id, 204, { status: "cancelled" });
  assert.equal((await receipt()).status, "cancelled");
  const nextCart = await call(customer, "GET", cart, 200);
  await call(customer, "PUT", cart, 204, { geo_zone_id: zone, item_id: item.id, version: nextCart.version, quantity: 2 });
  const { groups: [nextGroup] } = await call(customer, "GET", cart, 200);
  await call(customer, "POST", "/api/offering/v1/purchases", 201, {
    geo_zone_id: zone, provider_id: menu.provider_id, currency: item.currency, quote: nextGroup.quote,
  }, { "Idempotency-Key": randomUUID() });
  const nextOrder = await receipt();
  const work = "/api/provider/v1/offering/work";
  const scope = { provider_id: menu.provider_id, order_id: nextOrder.id };
  await call(provider, "PATCH", work, 204, { ...scope, status: "submitted", next_status: "accepted" }, undefined, true);
  const completed = { ...scope, status: "accepted", next_status: "fulfilled", delivered_lines: [{ line_number: 1, quantity: 2 }], empty_cans_returned: 1, opening_cans: 0 };
  await call(provider, "PATCH", work, 204, completed, undefined, true);
  await call(provider, "PATCH", work, 204, completed, undefined, true);
  const khata = "/api/provider/v1/offering/water-khata";
  const overviewPath = `${khata}/overview?provider_id=${scope.provider_id}`;
  const customerKhata = "/api/offering/v1/water-khata";
  assert.equal((await call(customer, "GET", customerKhata, 200, undefined, undefined, true)).can_inventory[0].cans_with_customer, 1);
  const overview = await call(provider, "GET", overviewPath, 200, undefined, undefined, true);
  assert.equal(overview.customer_count, 1);
  assert.equal(overview.customers[0].accounts[0].order_id, scope.order_id);
  assert.equal(overview.can_inventory.cans_with_customer, 1);
  assert.equal(overview.items[0].cans, overview.totals[0].cans);
  const returnKey = { "Idempotency-Key": randomUUID() };
  await call(provider, "PATCH", khata, 204, { ...scope, empty_cans_returned: 1 }, returnKey, true);
  await call(provider, "PATCH", khata, 204, { ...scope, empty_cans_returned: 1 }, returnKey, true);
  assert.equal((await call(customer, "GET", customerKhata, 200, undefined, undefined, true)).can_inventory[0].cans_with_customer, 0);
  await call(provider, "POST", khata, 204, { ...scope, amount_minor: 100, reference: "Fixture payment" }, { "Idempotency-Key": randomUUID() }, true);
  const paid = await call(provider, "GET", overviewPath, 200, undefined, undefined, true);
  assert.equal(paid.totals[0].payments_minor, 100);
  assert.equal(paid.can_inventory.cans_with_customer, 0);
}

async function issueBill(customer, office) {
  const { recipients } = await call(office, "GET", `${officeBills}/schedules?zonity_id=${zone}&roster=1`, 200);
  assert.equal(recipients.length, 1);
  const description = "Workspace maintenance";
  await call(office, "POST", `${officeBills}/schedules?zonity_id=${zone}`, 204, {
    name: description, amount_minor: 12500, frequency: "once", start_month: billingMonth, due_day: 28,
    recipient_ids: recipients.map(recipient => recipient.id), request_id: randomUUID().replaceAll("-", ""),
  });
  const { bills: rows } = await call(customer, "GET", bills, 200);
  const bill = rows.find(row => row.name === description);
  assert.ok(bill, "Residents can see the bill issued to them");
  await call(office, "PATCH", `${officeBills}/bills?zonity_id=${zone}`, 204, { bill_id: bill.id, payment_reference: "WORKSPACE-01" });
  const paid = (await call(customer, "GET", bills, 200)).bills.find(row => row.id === bill.id);
  assert.equal(paid.payment_reference, "WORKSPACE-01");
  assert.ok(paid.paid_at);
}

async function browserChecks(customer, provider, office) {
  const browser = await chromium.launch();
  try {
    async function pageFor(ctx) {
      const web = await browser.newContext({ baseURL: origin, storageState: await ctx.storageState(),
        viewport: { width: 390, height: 844 }, timezoneId: "UTC", serviceWorkers: "block" });
      await web.route("**/*", route => new URL(route.request().url()).origin === origin ? route.continue() : route.abort());
      return web.newPage();
    }
    const buyer = await pageFor(customer);
    if (mode === "ui-only") {
      await buyer.goto("/app/offerings");
      await buyer.getByRole("link", { name: "Water Can", exact: true }).click();
      await expect(buyer).toHaveURL(/\/app\/offerings\/water-can/);
      await buyer.getByRole("button", { name: /Add Drinking water can/ }).click();
      await buyer.getByRole("link", { name: /Cart/ }).first().click();
      await buyer.getByRole("button", { name: "Confirm order" }).click();
      await expect(buyer.getByText(/Order placed for/)).toBeVisible();
      const service = await pageFor(provider);
      await service.clock.setFixedTime(new Date(metadata.date + "T00:00:00Z"));
      await service.goto("/provider/work");
      await service.getByRole("button", { name: "Delivery schedule", exact: true }).click();
      await service.getByLabel("Delivery date").fill(metadata.date);
      const runs = service.getByRole("list", { name: "Delivery windows in time order" });
      await expect(runs).toContainText("Greenwood Residency");
      await expect(runs.getByRole("listitem").first()).toContainText("1 order · 1 can");
      const admin = await pageFor(office);
      await admin.goto("/provider/office");
      await expect(admin.getByRole("heading", { name: "Greenwood Residency" })).toBeVisible();
      await expect(admin.getByRole("link", { name: "Bills", exact: true })).toHaveCount(0);
    } else {
      const admin = await pageFor(office);
      await admin.goto("/provider/office");
      await admin.getByRole("link", { name: "Bills", exact: true }).click();
      await expect(admin).toHaveURL(/\/provider\/mini-apps\/bills\//);
      await admin.getByRole("button", { name: /add bill/i }).click();
      await admin.getByLabel("Bill name").fill("Shared workspace bill");
      await admin.getByRole("spinbutton", { name: "Amount per member (₹)", exact: true }).fill("125");
      await admin.getByLabel("Frequency").selectOption("once");
      admin.once("dialog", dialog => dialog.accept());
      await admin.getByRole("button", { name: "Save bill" }).click();
      await expect(admin.getByText("Shared workspace bill", { exact: true }).first()).toBeVisible();
      await buyer.goto("/app/mini-apps/bills/");
      await expect(buyer.getByRole("heading", { name: "Shared workspace bill" })).toBeVisible();
    }
  } finally {
    await browser.close();
  }
}

try {
  const [customer, provider, office, anon] = await Promise.all([context(), context(), context(), context()]);
  await call(anon, "GET", "/internal/v1/zonapps/office-context", 404);
  await call(anon, "GET", "/api/app/v1/not-in-this-scenario", 501);
  await signIn(customer, "app", "+12025550101");
  assert.equal((await signIn(provider, "provider", "+12025550102")).work_type, "service-provider");
  assert.equal((await signIn(office, "provider", "+12025550103")).work_type, "office");
  if (mode === "app-only") {
    await call(customer, "GET", "/app/offerings", 404);
    assert.equal((await call(customer, "GET", "/api/customer/v1/applications/water-can/workspace", 200)).fixture, false);
    assert.equal((await call(provider, "GET", "/api/provider/v1/applications/water-can/workspace", 200)).fixture, false);
    const assignments = await call(office, "GET", "/api/provider/v1/office", 200);
    assert.equal(assignments.zonities[0].id, zone);
    assert.deepEqual(assignments.apps, ["bills"]);
    await bookWater(customer, provider);
    await issueBill(customer, office);
  } else {
    if (mode === "ui-only") {
      await call(anon, "POST", "/_pilot/reset", 204);
      await call(anon, "GET", "/app/mini-apps/water-can/", 404);
      await call(customer, "GET", bills, 404);
    }
    await browserChecks(customer, provider, office);
  }
  if (mode !== "ui-only") {
    const schedule = `${officeBills}/schedules?zonity_id=${zone}`;
    await call(anon, "GET", bills, 401, undefined, { "X-Appliance-Auth-Audience": "customer" });
    await call(provider, "GET", schedule, 403, undefined, { "X-Zonapp-Provider-Grant": "forged" });
    await call(office, "GET", officeBills + "/schedules?zonity_id=another-zonity", 403);
  }
  await call(customer, "POST", "/api/app/v1/auth/logout", 200, {}, undefined, true);
  await call(customer, "GET", "/api/app/v1/auth/session", 401);
  console.log(mode + " passed. Platform auth exchanges checked against OpenAPI: " + [...operations].sort().join(", "));
} finally {
  await Promise.all(contexts.map(context => context.dispose()));
}
