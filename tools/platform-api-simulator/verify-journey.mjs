import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { compose, exchangeValidator } from "../../scripts/api-contract/lib.mjs";

const require = createRequire(new URL("../../services/controlplane-ui/verification/browser/package.json", import.meta.url));
const { chromium, expect } = require("@playwright/test");
const origin = new URL(process.argv[2] ?? "").origin;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/, "Use a local development workspace URL");
const validate = exchangeValidator(compose());
const exchanges = [];
const outside = [];
const apiErrors = [];
const validated = new Set();

function reset(scenario) {
  return fetch(`${origin}/_pilot/reset?scenario=${scenario}`, { method: "POST" }).then(response => {
    assert.equal(response.status, 204);
  });
}

const metadata = await fetch(origin + "/_pilot").then(response => response.json());
assert.match(metadata.date, /^\d{4}-\d{2}-\d{2}$/);
const browser = await chromium.launch();
async function persona(role) {
  const context = await browser.newContext({
    baseURL: origin, serviceWorkers: "block", timezoneId: "UTC", viewport: { width: 390, height: 844 },
  });
  await context.route("**/*", route => {
    if (new URL(route.request().url()).origin === origin) return route.continue();
    outside.push(route.request().url());
    return route.abort();
  });
  const page = await context.newPage();
  await page.clock.setFixedTime(new Date(metadata.date + "T00:00:00Z"));
  page.on("response", response => {
    const path = new URL(response.url()).pathname;
    if (!path.startsWith("/api/")) return;
    if (response.status() >= 400) apiErrors.push(`${response.request().method()} ${path} ${response.status()}`);
    if (response.status() >= 400 || !/\/(cart|menus|purchases|water-delivery-day|orders\/[^/]+)$/.test(path)) return;
    exchanges.push((async () => {
      const request = response.request();
      const status = response.status();
      const id = validate({
        method: request.method(), path: request.url(), status,
        requestHeaders: request.headers(), requestBody: request.postData() ?? undefined,
        responseHeaders: response.headers(), responseBody: status === 204 ? undefined : await response.text(),
      });
      validated.add(id);
    })().catch(error => error));
  });
  await page.goto("/_pilot/session/" + role);
  return page;
}

try {
  await reset("water-can");
  const customer = await persona("customer");
  await customer.getByRole("link", { name: "Water Can", exact: true }).click();
  await expect(customer).toHaveURL(/\/app\/mini-apps\/water-can\//);
  const firstSlot = customer.getByRole("region", { name: "Delivery slots" }).locator("time").first();
  await expect(firstSlot).toHaveAttribute("datetime", metadata.date + "T07:00:00Z");
  await customer.getByRole("button", { name: /Add (to cart|one Drinking water can)/ }).click();
  await customer.getByRole("link", { name: /View cart/ }).click();
  await expect(customer.getByRole("heading", { name: "Cart", exact: true })).toBeVisible();
  await customer.getByRole("button", { name: "Confirm order" }).click();
  await expect(customer.getByText(/Order placed for/)).toBeVisible();
  const [original] = await customer.request.get("/api/offering/v1/purchases").then(response => response.json()).then(result => result.orders);
  assert.equal(original.water_delivery.start, metadata.date + "T07:00:00Z");

  const provider = await persona("provider");
  await provider.getByRole("button", { name: "Delivery schedule", exact: true }).click();
  await provider.getByLabel("Delivery date").fill(metadata.date);
  const runs = provider.getByRole("list", { name: "Delivery windows in time order" }).getByRole("listitem");
  await expect(runs.first()).toContainText("1 order · 1 can");
  await expect(runs.first()).toContainText("2.4 km");
  await runs.first().getByRole("button", { name: /Turn off window/ }).click();
  await expect(runs.first()).toContainText("Off for this date");
  await expect(runs.nth(1)).toContainText("1 order · 1 can");

  await customer.goto("/app/notifications");
  const receipt = customer.locator("summary").filter({ hasText: "Water Can" });
  await expect(receipt).toContainText("Delivery changed");
  const [moved] = await customer.request.get("/api/offering/v1/purchases").then(response => response.json()).then(result => result.orders);
  assert.equal(moved.id, original.id);
  assert.equal(moved.water_delivery.start, metadata.date + "T15:00:00Z");
  await receipt.press("Enter");
  await customer.getByRole("button", { name: "Cancel order", exact: true }).click();
  await customer.getByRole("dialog", { name: "Cancel this order?" }).getByRole("button", { name: "Cancel order", exact: true }).click();
  await expect(receipt).toContainText("Cancelled");
  await customer.goto("/app/activity");
  await expect(receipt).toContainText("Cancelled");

  const wrongRole = await customer.request.get("/api/provider/v1/offering/water-delivery-day");
  assert.equal(wrongRole.status(), 401);
  const forged = await fetch(origin + "/api/customer/v1/applications/water-can/workspace", {
    headers: { "X-Appliance-Auth-Audience": "customer", "X-Appliance-Auth-Domain": "application",
      "X-Appliance-Auth-Method": "mobile_otp", "X-Appliance-Operator-Account-ID": "forged", "X-Appliance-Operator-User-ID": "forged" },
  });
  assert.equal(forged.status, 401);

  await reset("no-slot");
  await customer.goto("/app/mini-apps/water-can/");
  await expect(customer.getByText("No delivery window is available yet.")).toBeVisible();
  const empty = await customer.request.get("/api/offering/v1/purchases").then(response => response.json());
  assert.deepEqual(empty.orders, []);

  const errors = (await Promise.all(exchanges)).filter(Boolean);
  assert.deepEqual(errors.map(error => error.message), []);
  assert.deepEqual(apiErrors, []);
  assert.deepEqual(outside, []);
  console.log("Water Can launch, checkout, day view, reschedule, cancellation, reset and audience isolation passed.");
  console.log("OpenAPI exchanges:", [...validated].sort().join(", "));
} catch (error) {
  console.error({ apiErrors, outside });
  throw error;
} finally {
  await browser.close();
  await reset("water-can");
}
