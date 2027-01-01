import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import { playwright } from "./playwright.mjs";
import { join } from "node:path";
import { compose, exchangeValidator } from "../../scripts/api-contract/lib.mjs";

const origin = new URL(process.argv[2] ?? "").origin;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/, "Use a fresh local workspace with the standalone UI");
const { chromium, expect } = playwright();
const validate = exchangeValidator(compose());
const paths = /^\/api\/(?:v1\/(?:auth\/session|operator(?:\/|$)|geo\/)|app\/v1\/onboarding\/|provider\/v1\/(?:provider\/|office(?:\/|$)))/;
const exchanges = [];
const validated = new Set();
const unimplemented = [];
const external = [];
const screenshotDir = process.env.SIMULATOR_SCREENSHOTS;
const browser = await chromium.launch();
const fieldZone = "Juniper Field Survey";
const providerName = "Juniper Field Services";
const password = "zon-simulator-only";
const metadata = await fetch(origin + "/_pilot").then(response => response.json());
assert.equal(metadata.ui, true);

async function newPage(options = {}) {
  const context = await browser.newContext({ baseURL: origin, serviceWorkers: "block", ...options });
  await context.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === origin || url.protocol === "blob:" || url.protocol === "data:") return route.continue();
    external.push(route.request().url());
    return route.abort();
  });
  const page = await context.newPage();
  page.setDefaultTimeout(7000);
  page.on("response", response => {
    const pathname = new URL(response.url()).pathname;
    const request = response.request();
    const status = response.status();
    if (pathname.startsWith("/api/") && status === 501) unimplemented.push(`${request.method()} ${pathname}`);
    if (!paths.test(pathname) || status < 200 || status >= 300) return;
    exchanges.push((async () => {
      const [responseBody, requestHeaders, responseHeaders] = await Promise.all([
        status === 204 ? undefined : response.text(), request.allHeaders(), response.allHeaders(),
      ]);
      const id = validate({
        method: request.method(), path: response.url(), status, requestHeaders, responseHeaders, responseBody,
        requestBody: request.postData() ?? undefined,
      });
      validated.add(id);
    })().catch(error => {
      if (error.message.includes("Response body is not available for a response that was navigated away from")) return;
      return new Error(`${request.method()} ${pathname}: ${error.message}`);
    }));
  });
  return page;
}

async function capture(page, name) {
  if (!screenshotDir) return;
  await mkdir(screenshotDir, { recursive: true });
  await page.screenshot({ path: join(screenshotDir, name + ".png") });
}

async function otp(page, audience, phone) {
  await page.goto(`/${audience}/login`);
  await page.getByRole("combobox", { name: /Country code/ }).selectOption("US");
  await page.getByLabel(audience === "app" ? "Mobile number" : "Work mobile number").fill(phone);
  await page.getByRole("button", { name: "Send verification code" }).click();
  await page.getByLabel("Six-digit code").fill("123456");
  await page.getByRole("button", { name: audience === "app" ? "Continue" : "Continue to workspace", exact: true }).click();
}

async function operatorSignIn(page) {
  await page.goto("/operator/login");
  await page.getByLabel("Operator username").fill("sim-operator");
  await page.getByLabel("Operator password", { exact: true }).fill(password);
  const login = page.waitForResponse(response => response.url().endsWith("/api/v1/operator/auth/login"));
  await page.getByRole("button", { name: "Sign in to operator workspace" }).click();
  const credentials = await (await login).json();
  assert.ok(credentials.accessToken);
  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();
}

async function editor(page) {
  await page.goto("/operator/geo");
  const details = page.getByRole("complementary", { name: "Zone details" });
  const name = details.getByRole("textbox", { name: "Microzone name" });
  await expect(page.getByText("Offline coordinate map", { exact: false }).last()).toBeVisible();
  await expect(details).toBeHidden();
  await page.getByRole("button", { name: "New zone" }).click();
  const canvas = await page.locator(".maplibregl-canvas").boundingBox();
  assert.ok(canvas);
  for (const [x, y] of [[.25, .30], [.74, .32], [.56, .58]]) {
    await page.touchscreen.tap(Math.round(canvas.x + canvas.width * x), Math.round(canvas.y + canvas.height * y));
  }
  await page.getByRole("button", { name: "Finish boundary" }).click();
  await name.fill(fieldZone);
  await details.getByRole("textbox", { name: "Description" }).fill("Surveyed using the mobile editor");
  const saved = page.waitForResponse(response => response.request().method() === "POST" && response.url().endsWith("/api/v1/geo/zones"));
  await details.getByRole("button", { name: "Save microzone" }).click();
  const { id } = await (await saved).json();
  assert.match(id, /^[a-f0-9-]{36}$/);
  await expect(details.getByRole("status")).toContainText("Microzone created.");
  await capture(page, "geo-mobile-saved");
  return id;
}

async function customerJourney() {
  const page = await newPage({ permissions: ["geolocation"], geolocation: { latitude: 12.9716, longitude: 77.5946 },
    viewport: { width: 390, height: 844 } });
  await otp(page, "app", "2025550104");
  await expect(page.getByRole("heading", { name: "Find a Zonity", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Find nearby Zonities" }).click();
  const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
  await dialog.getByRole("radio", { name: /Cedar Grove/ }).check();
  await expect(dialog.getByRole("radio", { name: new RegExp(fieldZone) })).toBeVisible();
  await dialog.getByRole("button", { name: "Request access" }).click();
  await expect(page.getByText("You joined Cedar Grove.")).toBeVisible();
  await page.getByRole("navigation", { name: "Customer workspace" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("heading", { name: "Dashboard", exact: true })).toBeVisible();
  await page.reload();
  const { memberships } = await page.request.get("/api/app/v1/onboarding/memberships").then(response => response.json());
  assert.deepEqual(memberships.map(member => [member.name, member.membership_type]), [["Cedar Grove", "resident"]]);
  await expect(page.getByRole("heading", { name: "Find a Zonity", exact: true })).toHaveCount(0);
  const denied = await page.request.get("/api/v1/geo/zones", { headers: { "X-Appliance-Operator-Account-ID": "default-operator-account" } });
  assert.equal(denied.status(), 401);
  await capture(page, "customer-after-joining");
}

async function providerJourney() {
  const page = await newPage({ viewport: { width: 1440, height: 900 } });
  await otp(page, "provider", "2025550105");
  await expect(page).toHaveURL(/\/provider\/profile$/);
  await page.getByRole("combobox", { name: "Work type" }).selectOption({ label: "Service Provider" });
  await page.getByRole("textbox", { name: "Name", exact: true }).fill(providerName);
  await page.getByRole("button", { name: "Save provider profile" }).click();
  await expect(page).toHaveURL(/\/provider$/);
  await expect(page.getByRole("heading", { name: "Dashboard", exact: true })).toBeVisible();
  await page.getByRole("button", { name: providerName + " account" }).click();
  await page.getByRole("link", { name: "Profile" }).click();
  const description = page.getByLabel("Description (optional)");
  await description.fill("Residential repairs and maintenance");
  await page.getByRole("button", { name: "Save provider profile" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Provider profile saved." })).toBeVisible();
  await page.reload();
  await expect(description).toHaveValue("Residential repairs and maintenance");
  await capture(page, "service-provider-profile");
}

async function officeJourney(operator) {
  const page = await newPage({ viewport: { width: 390, height: 844 } });
  await otp(page, "provider", "2025550104");
  await expect(page).toHaveURL(/\/provider\/profile$/);
  await page.getByRole("combobox", { name: "Work type" }).selectOption({ label: "Zonity Admin Team" });
  await page.getByRole("link", { name: "Set up Zonity Admin Team" }).click();
  await expect(page.getByText("You are a resident of Cedar Grove.")).toBeVisible();
  await page.getByRole("button", { name: "Request Admin access" }).click();
  await expect(page.getByRole("button",{name:"Request pending"})).toBeDisabled();
  await expect(page.getByRole("region",{name:"Units"})).toHaveCount(0);
  await operator.goto("/operator/zonities/administrators");
  await operator.getByRole("combobox",{name:"Zonity",exact:true}).selectOption({label:"Cedar Grove"});
  await expect(operator.getByText("No active Admin. Operator controls remain available.")).toBeVisible();
  await operator.getByRole("button",{name:"Approve",exact:true}).click();
  await expect(operator.getByText("+12025550104 · Admin")).toBeVisible();
  await page.getByRole("button",{name:"Refresh status"}).click();
  await expect(page.getByRole("heading", { name: "Cedar Grove", exact: true })).toBeVisible();
  await page.goto("/provider");
  await expect(page).toHaveURL(/\/provider\/office$/);
  await expect(page.getByRole("heading", { name: "Cedar Grove", exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Units" }).getByRole("combobox", { name: "Layout" })).toBeVisible();
  const otherZonity = await page.request.get("/api/provider/v1/office/unit-directory?zonity_id=pilot-zonity");
  assert.equal(otherZonity.status(), 403);
  if (metadata.apps.includes("bills")) {
    await page.getByRole("link", { name: "Bills", exact: true }).click();
    await expect(page.getByRole("button", { name: "Add bill" })).toBeVisible();
  }
}

async function operatorJourney(page) {
  await page.goto("/operator");
  const pending = page.getByRole("region", { name: "Pending requests" });
  await expect(pending.getByText("Cedar Repairs", { exact: true })).toBeVisible();
  await pending.getByRole("link", { name: "Open request queue" }).click();
  const request = page.getByRole("listitem").filter({ hasText: "Cedar Repairs" });
  await request.locator("summary").click();
  await request.getByRole("textbox", { name: "Decision reason (optional)" }).fill("Verified the service details");
  await request.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(request.getByText("Approved", { exact: true })).toBeVisible();
  await page.goto("/operator/providers");
  await expect(page.getByText(providerName, { exact: true }).first()).toBeVisible();
  await page.goto("/operator/offerings");
  const toggle = page.getByRole("switch", { name: "Home repairs for external providers" });
  await expect(toggle).toBeChecked();
  await toggle.click();
  await page.getByRole("button", { name: "Save service catalog" }).click();
  await expect(page.getByText("Service catalog saved.")).toBeVisible();
  await page.reload();
  await expect(toggle).toHaveCount(1);
  await expect(toggle).not.toBeChecked();
  await capture(page, "operator-catalog");
}

async function geoRecords(page, id) {
  await page.goto("/operator/geo/zones");
  const row = page.getByRole("row").filter({ hasText: fieldZone });
  await expect(row.getByText(id, { exact: true })).toBeVisible();
  await page.getByRole("searchbox").fill(fieldZone);
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(row).toBeVisible();
  await page.getByRole("link", { name: "Snapshots", exact: true }).click();
  const exported = page.waitForResponse(response => response.request().method() === "POST" && response.url().endsWith("/api/v1/geo/snapshots"));
  await page.getByRole("button", { name: "Create snapshot" }).click();
  const { snapshotId } = await (await exported).json();
  assert.match(snapshotId, /^\d{8}T\d{6}Z-[a-f0-9]{16}$/);
  await expect(page.getByLabel("Actions for snapshot " + snapshotId)).toBeVisible();

  await page.goto(`/operator/geo?zone=${id}`);
  await page.getByRole("button", { name: "Details", exact: true }).click();
  const details = page.getByRole("complementary", { name: "Zone details" });
  const name = details.getByRole("textbox", { name: "Microzone name" });
  await expect(name).toHaveValue(fieldZone);
  await name.fill(fieldZone + " edited");
  await details.getByRole("button", { name: "Update microzone" }).click();
  await expect(details.getByRole("status")).toContainText("Microzone updated.");
  await page.goto("/operator/geo/zones");
  await expect(page.getByRole("button", { name: fieldZone + " edited", exact: true })).toBeVisible();

  await page.goto("/operator/geo/snapshots");
  async function snapshotAction(label) {
    await page.getByLabel("Actions for snapshot " + snapshotId).click();
    await page.getByRole("button", { name: label + " snapshot " + snapshotId }).click();
    const confirm = page.getByRole("dialog", { name: label + " this snapshot?" })
      .getByRole("button", { name: label + " snapshot", exact: true });
    await expect(confirm).toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(page.viewportSize().width);
    await confirm.tap();
  }
  await snapshotAction("Load");
  await expect(page.getByRole("status")).toContainText("Loaded 2 zones");
  await snapshotAction("Delete");
  await expect(page.getByText("No snapshots have been created yet.")).toBeVisible();
  await page.goto("/operator/geo/zones");
  await expect(page.getByRole("button", { name: fieldZone, exact: true })).toBeVisible();
  await expect(page.getByText(fieldZone + " edited", { exact: true })).toHaveCount(0);
}

async function readOnlyGeo(id) {
  const page = await newPage();
  await page.goto(`/operator/login?next=/operator/geo%3Fzone%3D${id}`);
  await page.getByLabel("Operator username").fill("sim-geo-reader");
  await page.getByLabel("Operator password", { exact: true }).fill(password);
  const session = page.waitForRequest(request => request.url().endsWith("/api/v1/auth/session") &&
    !!request.headers().authorization);
  await page.getByRole("button", { name: "Sign in to operator workspace" }).click();
  const { authorization } = (await session).headers();
  assert.match(authorization, /^Bearer [a-f0-9]{32}$/);
  await expect(page).toHaveURL(new RegExp("/geo\\?zone=" + id));
  await expect(page.getByRole("group", { name: "Map editing tools" })).toBeHidden();
  await page.getByRole("button", { name: "Details", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Microzone name" })).toHaveValue(fieldZone);
  await expect(page.getByRole("textbox", { name: "Microzone name" })).toBeDisabled();
  const headers = { Authorization: authorization };
  assert.equal((await page.request.delete("/api/v1/geo/zones/" + id, { headers })).status(), 403);
  assert.equal((await page.request.get("/api/v1/operator/overview", { headers })).status(), 403);
}

try {
  const operator = await newPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await operatorSignIn(operator);
  const zoneID = await editor(operator);
  console.log("Geo mobile drawing and save passed.");
  await customerJourney();
  console.log("New customer OTP, discovery, resident join and reload passed.");
  await providerJourney();
  await officeJourney(operator);
  console.log("New Service Provider profile and Zonity Admin Team setup passed.");
  await operatorJourney(operator);
  console.log("Operator overview, request approval, provider listing and catalog update passed.");
  await geoRecords(operator, zoneID);
  await readOnlyGeo(zoneID);
  console.log("Geo registry, edit, snapshot create/load/delete, and read-only permission checks passed.");
  assert.deepEqual((await Promise.all(exchanges)).filter(Boolean).map(error => error.message), []);
  for (const expected of ["operatorLogin", "findNearbyOnboardingZones", "requestCustomerZoneMembership",
    "listCustomerMemberships", "createProviderProfile", "updateProviderProfile", "setUpZonityOffice", "getOfficeUnitDirectory", "getOperatorZonityOffice", "manageOperatorZonityOffice",
    "getOperatorOverview", "reviewOperatorOfferingAccessRequest", "listOperatorProviders", "updateOfferingCatalog",
    "saveGeoZone", "searchGeoZones", "exportGeoSnapshot", "loadGeoSnapshot", "deleteGeoSnapshot"]) {
    assert.ok(validated.has(expected), "Missing validated exchange for " + expected);
  }
  assert.deepEqual(unimplemented, []);
  assert.deepEqual(external, []);
  console.log("OpenAPI exchanges:", [...validated].sort().join(", "));
} catch (error) {
  console.error({ unimplemented, external });
  throw error;
} finally {
  await browser.close();
}
