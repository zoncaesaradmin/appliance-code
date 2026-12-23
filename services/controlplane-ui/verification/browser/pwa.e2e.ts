import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import type { Locator, Page } from "@playwright/test";
import { accessibility, business, capture, expect, locality, longLocality, noOverflow, test } from "./fixtures";

const phone = { width: 360, height: 800 };
const wide = { width: 1440, height: 900 };

for (const viewport of [{ width: 320, height: 760 }, wide]) {
  test(`Geo snapshots load the selected copy at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ operator: true });
    const latest = "20261222T120000Z-bbbbbbbbbbbbbbbb";
    const older = "20261221T120000Z-aaaaaaaaaaaaaaaa";
    const writes: string[] = [];
    const zones = { current: "Live Hill", restored: "Old Riverside" };
    let activeZone = zones.current;
    await page.setViewportSize(viewport);
    await page.route("**/api/v1/auth/session", route => route.fulfill({ json: { permissions: ["geo.read", "geo.write"] } }));
    await page.route("**/api/v1/geo/snapshots", route => route.fulfill({ json: { prefix: "", snapshots: [
      { snapshotId: latest, exportedAt: "2026-12-22T12:00:00Z", zoneCount: 2, compressedBytes: 4096 },
      { snapshotId: older, exportedAt: "2026-12-21T12:00:00Z", zoneCount: 1, compressedBytes: 2048 }
    ] } }));
    await page.route("**/api/v1/geo/snapshots/*/load", async route => {
      expect(route.request().method()).toBe("POST");
      const id = new URL(route.request().url()).pathname.split("/").at(-2)!;
      writes.push(id);
      if (writes.length === 1) return route.fulfill({ status: 409, body: "another Geo write is in progress" });
      activeZone = zones.restored;
      return route.fulfill({ json: { snapshotId: id, zoneCount: 1 } });
    });
    await page.route("**/api/v1/geo/zones/search?**", route => route.fulfill({ json: {
      total: 1, limit: 25, offset: 0, zones: [{
        id: "2ddd1784-e279-4767-a247-79ec8ad46454", name: activeZone, zone_type: "residential",
        center_latitude: 12.9, center_longitude: 77.6, area_sq_m: 100, updated_at: "2026-12-22T12:00:00Z"
      }]
    } }));

    await page.goto("/geo/snapshots");
    await expect(page.getByText("2 snapshots", { exact: true })).toBeVisible();
    const actions = page.getByLabel(`Actions for snapshot ${older}`);
    const load = page.getByRole("button", { name: `Load snapshot ${older}` });
    await actions.press("Enter");
    await expect(load).toBeInViewport({ ratio: 1 });
    await noOverflow(page);
    await capture(page, `geo-snapshot-actions-${viewport.width}`);
    await load.click();
    const confirm = page.getByRole("dialog", { name: "Load this snapshot?" });
    await expect(confirm.getByRole("button", { name: "Cancel" })).toBeFocused();
    await expect(confirm.getByText(new RegExp(older))).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(confirm).toHaveCount(0);
    await expect(actions).toBeFocused();
    expect(writes).toEqual([]);

    await actions.click();
    await load.click();
    const submit = confirm.getByRole("button", { name: "Load snapshot", exact: true });
    await submit.click();
    await expect(confirm.getByRole("alert")).toHaveText("Another Geo update is in progress. Try again.");
    await expect(submit).toBeFocused();
    await accessibility(page, ".snapshot-load-dialog");
    await capture(page, `geo-snapshot-confirm-${viewport.width}`);
    await submit.click();
    await expect(confirm).toHaveCount(0);
    await expect(actions).toBeFocused();
    await expect(page.getByRole("status")).toContainText("Loaded 1 zone");
    await expect(page.getByText("2 snapshots", { exact: true })).toBeVisible();
    expect(writes).toEqual([older, older]);
    await page.getByRole("link", { name: "Registry", exact: true }).click();
    await expect(page.getByText(zones.restored, { exact: true })).toBeVisible();
    await expect(page.getByText(zones.current, { exact: true })).toHaveCount(0);
  });
}

for (const viewport of [{ width: 320, height: 760 }, wide]) {
  test(`Geo snapshots delete only the confirmed copy at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ operator: true });
    const latest = "20261222T120000Z-bbbbbbbbbbbbbbbb";
    const older = "20261221T120000Z-aaaaaaaaaaaaaaaa";
    const deletes: string[] = [];
    let removed = false;
    await page.setViewportSize(viewport);
    await page.route("**/api/v1/auth/session", route => route.fulfill({ json: { permissions: ["geo.read", "geo.write"] } }));
    await page.route("**/api/v1/geo/snapshots", route => route.fulfill({ json: { prefix: "", snapshots: [
      ...(!removed ? [{ snapshotId: latest, exportedAt: "2026-12-22T12:00:00Z", zoneCount: 2, compressedBytes: 4096, operatorAccountId: "default-operator-account" }] : []),
      { snapshotId: older, exportedAt: "2026-12-21T12:00:00Z", zoneCount: 1, compressedBytes: 2048 }
    ] } }));
    await page.route("**/api/v1/geo/snapshots/*", route => {
      expect(route.request().method()).toBe("DELETE");
      deletes.push(new URL(route.request().url()).pathname.split("/").at(-1)!);
      if (deletes.length === 1) return route.fulfill({ status: 502, body: "temporary storage failure" });
      removed = true;
      return route.fulfill({ status: 204 });
    });

    await page.goto("/geo/snapshots");
    await expect(page.getByText("2 snapshots", { exact: true })).toBeVisible();
    const actions = page.getByLabel(`Actions for snapshot ${latest}`);
    const remove = page.getByRole("button", { name: `Delete snapshot ${latest}` });
    await actions.press("Enter");
    await expect(page.getByRole("button", { name: `Load snapshot ${latest}` })).toBeVisible();
    await expect(remove).toBeInViewport({ ratio: 1 });
    await noOverflow(page);
    await capture(page, `geo-snapshot-delete-actions-${viewport.width}`);
    await remove.click();
    const dialog = page.getByRole("dialog", { name: "Delete this snapshot?" });
    await expect(dialog.getByRole("button", { name: "Cancel" })).toBeFocused();
    await expect(dialog.getByText("This permanently deletes the saved copy. Your live Geo zones will stay in the registry.")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(actions).toBeFocused();
    expect(deletes).toEqual([]);

    await actions.click();
    await remove.click();
    const confirm = dialog.getByRole("button", { name: "Delete snapshot", exact: true });
    await confirm.click();
    await expect(dialog.getByRole("alert")).toHaveText("The snapshot could not be deleted. Try again.");
    await expect(confirm).toBeFocused();
    await accessibility(page, ".snapshot-load-dialog");
    await capture(page, `geo-snapshot-delete-confirm-${viewport.width}`);
    await confirm.click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Refresh" })).toBeFocused();
    await expect(page.getByText("1 snapshot", { exact: true })).toBeVisible();
    await expect(page.getByLabel(`Actions for snapshot ${older}`)).toBeVisible();
    await expect(page.getByText("Latest", { exact: true })).toBeVisible();
    await expect(page.getByRole("status")).toContainText("Deleted snapshot");
    await page.getByLabel(`Actions for snapshot ${older}`).click();
    await expect(page.getByRole("button", { name: `Load snapshot ${older}` })).toBeVisible();
    await expect(page.getByRole("button", { name: `Delete snapshot ${older}` })).toHaveCount(0);
    expect(deletes).toEqual([latest, latest]);
  });
}

test.describe("static PWA fallback", () => {
  test.use({ serviceWorkers: "allow" });

  test("loads Provider sign-in despite an offline hint and recovers from a failed connection", async ({ page, context }) => {
    const assetTypes = new Map([
      ["/sw.js", "text/javascript"],
      ["/offline.js", "text/javascript"],
      ["/offline.html", "text/html"],
      ["/offline.css", "text/css"]
    ]);
    let serviceReachable = true;
    const server = createServer((request, response) => {
      response.setHeader("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'");
      const path = request.url ?? "";
      const contentType = assetTypes.get(path);
      if (contentType) {
        response.setHeader("Content-Type", contentType);
        // Simulate an unreliable online hint in the worker while the network still works.
        if (path === "/sw.js") response.write('Object.defineProperty(navigator, "onLine", { value: false });\n');
        response.end(readFileSync(new URL(`../../public${path}`, import.meta.url), "utf8"));
      } else if (request.url === "/provider/login" && serviceReachable) {
        response.setHeader("Content-Type", "text/html");
        response.end('<!doctype html><html lang="en"><title>Provider Sign-In</title><h1>Provider Sign-In</h1></html>');
      } else {
        response.destroy();
      }
    });
    await new Promise<void>(resolve => server.listen(0, "127.0.0.1", resolve));
    try {
      const signIn = `http://127.0.0.1:${(server.address() as AddressInfo).port}/provider/login`;
      await page.goto(signIn);
      await page.evaluate(() => navigator.serviceWorker.register("/sw.js"));
      await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
      await page.reload();
      await expect(page.getByRole("heading", { name: "Provider Sign-In" })).toBeVisible();

      serviceReachable = false;
      await page.reload();
      await expect(page.getByRole("heading", { name: "Connection unavailable" })).toBeVisible();
      await context.setOffline(true);
      await expect(page.getByRole("heading", { name: "No internet connection" })).toBeVisible();
      for (const viewport of [{ width: 320, height: 760 }, wide]) {
        await page.setViewportSize(viewport);
        await noOverflow(page);
        await capture(page, `provider-offline-${viewport.width}`);
      }

      serviceReachable = true;
      await context.setOffline(false);
      await page.getByRole("link", { name: "Retry" }).click();
      await expect(page).toHaveURL(signIn);
      await expect(page.getByRole("heading", { name: "Provider Sign-In" })).toBeVisible();
    } finally {
      server.closeAllConnections();
      await new Promise<void>(resolve => server.close(() => resolve()));
    }
  });
});

for (const viewport of [{ width: 320, height: 800 }, wide]) {
  test("existing Zonity members cannot request access again at " + viewport.width + "px", async ({ page, context, arrange }) => {
    await arrange();
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
    await page.setViewportSize(viewport);
    const joined = { id: "greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0 };
    const stale = { ...joined, id: "east", name: "East Courtyard", distance_km: 0.7 };
    let includeMore = false;
    let failedPage = false;
    let submissions = 0;
    await page.route("**/api/app/v1/onboarding/nearby", route => {
      const body = route.request().postDataJSON();
      expect(body).toMatchObject({ latitude: 12.97, longitude: 77.59, radius_km: 10 });
      if (!body.offset) return route.fulfill({ json: { zones: [joined], ...(includeMore ? { next_offset: 1 } : {}) } });
      expect(body.offset).toBe(1);
      if (!failedPage) {
        failedPage = true;
        return route.fulfill({ status: 503, json: { detail: "Nearby zone discovery is unavailable." } });
      }
      return route.fulfill({ json: { zones: [stale] } });
    });
    await page.route("**/api/app/v1/onboarding/join", route => {
      submissions++;
      expect(route.request().postDataJSON().zone_id).toBe(stale.id);
      return route.fulfill({
        status: 409, contentType: "application/problem+json",
        json: { status: 409, code: "already_member", detail: "You are already a member of this Zonity." }
      });
    });
    await page.goto("/app/memberships");
    const opener = page.getByRole("button", { name: "Join a Zonity" });
    await expect(page.getByRole("rowheader", { name: locality })).toBeVisible();
    await opener.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
    await expect(dialog.getByText("Already a member", { exact: true })).toBeVisible();
    await expect(dialog.getByRole("radio")).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Request access" })).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Choose another location" })).toBeEnabled();
    expect(submissions).toBe(0);
    await noOverflow(page);
    await accessibility(page);
    await capture(page, "zonity-already-member-" + viewport.width);

    includeMore = true;
    await page.keyboard.press("Escape");
    await expect(opener).toBeFocused();
    await opener.press("Enter");
    const more = dialog.getByRole("button", { name: "More Zonities" });
    await more.click();
    await expect(dialog.getByRole("alert")).toContainText("Nearby zone discovery is unavailable.");
    await expect(dialog.getByText("Already a member", { exact: true })).toHaveCount(1);
    await more.click();
    await expect(more).toHaveCount(0);
    await expect(dialog.getByRole("group", { name: "Nearby zonities" }).locator("strong")).toHaveText([locality, stale.name]);
    await dialog.getByRole("radio", { name: /East Courtyard/ }).check();
    await dialog.getByRole("button", { name: "Request access" }).press("Enter");
    await expect(dialog.getByRole("status").filter({ hasText: "You are already a member of East Courtyard." })).toBeAttached();
    await expect(dialog.getByText("Already a member", { exact: true })).toHaveCount(2);
    await expect(dialog.getByRole("button", { name: "Request access" })).toHaveCount(0);
    await expect(dialog.locator(".application-zone-option--member").filter({ hasText: stale.name })).toBeFocused();
    await expect(page.getByText(/^You joined/)).toHaveCount(0);
    await expect(page).toHaveURL(/\/app\/memberships$/);
    expect(submissions).toBe(1);
    await capture(page, "zonity-duplicate-response-" + viewport.width);
  });
}

test("first customer sign-in leads to Find a Zonity until an approved join", async ({ page, context, arrange }) => {
  await arrange();
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
  await page.addInitScript(() => Object.assign(window, {
    ZON_MINI_APPS: [
      { id: "water-can", title: "Water Can", audiences: ["customer"] },
      { id: "bills", title: "Bills", audiences: ["customer"] }
    ]
  }));
  let authenticated = false;
  await page.route("**/api/app/v1/auth/session", route => route.fulfill({ json: { authenticated } }));
  await page.route("**/api/app/v1/auth/otp/challenges", route => route.fulfill({ json: { challenge_id: "test-challenge" } }));
  await page.route("**/api/app/v1/auth/otp/verify", route => {
    authenticated = true;
    return route.fulfill({ json: {} });
  });

  let joined = false;
  let membershipReads = 0;
  let purchaseReads = 0;
  let nearbyReads = 0;
  const firstRead = Promise.withResolvers<void>();
  await page.route("**/api/app/v1/onboarding/memberships", async route => {
    if (++membershipReads === 1) {
      await firstRead.promise;
      return route.fulfill({ status: 503, json: { title: "Temporarily unavailable" } });
    }
    return route.fulfill({ json: {
      memberships: joined ? [{ zone_id: "greenwood", name: locality, operator_account_id: "test-operator", membership_type: "resident" }] : []
    } });
  });
  await page.route("**/api/offering/v1/purchases", route => {
    purchaseReads++;
    return route.fallback();
  });
  await page.route("**/api/offering/v1/advertisements**", route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith("/image")) return route.fulfill({ status: 200, contentType: "image/jpeg", body: Buffer.from("/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=", "base64") });
    const zone = url.searchParams.get("geo_zone_id") || "greenwood";
    return route.fulfill({ json: { geo_zone_id: zone, advertisements: [
      { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", title: "Water can delivery", href: `/app/offerings/water-can?zone_id=${zone}`, sponsored: false, image_url: `/api/offering/v1/advertisements/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/image?geo_zone_id=${zone}` }
    ] } });
  });
  await page.route("**/api/app/v1/onboarding/nearby", route => {
    nearbyReads++;
    return route.fulfill({ json: {
      zones: [{ id: "greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0, inside_boundary: true }]
    } });
  });
  await page.route("**/api/app/v1/onboarding/join", route => {
    expect(route.request().postDataJSON()).toMatchObject({ zone_id: "greenwood", membership_type: "resident" });
    joined = true;
    return route.fulfill({ json: { zone_id: "greenwood", status: "approved", approval_mode: "auto_no_admin", membership_type: "resident" } });
  });

  const heading = page.getByRole("heading", { name: "Find a Zonity", exact: true });
  const miniApps = page.getByRole("region", { name: "Products & services", exact: true });
  try {
    await page.goto("/app/login");
    await page.getByLabel("Mobile number").fill("9876543210");
    await page.getByRole("button", { name: "Send verification code" }).click();
    await page.getByLabel("Six-digit code").fill("123456");
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page).toHaveURL(/\/app$/);
    await expect(page.getByText("Loading zonity memberships…")).toBeVisible();
    await expect(miniApps).toHaveCount(0);
    await expect(heading).toHaveCount(0);
  } finally {
    firstRead.resolve();
  }
  await expect(page.getByRole("alert")).toContainText("Could not load zonity memberships.");
  await expect(heading).toHaveCount(0);
  await page.getByRole("button", { name: "Retry zonity memberships" }).click();
  await expect(heading).toBeFocused();
  await expect(miniApps).toHaveCount(0);
  await expect(page.getByRole("link", { name: /^Activity In progress/ })).toHaveCount(0);
  expect(purchaseReads).toBe(0);
  expect(nearbyReads).toBe(0);

  const find = page.getByRole("button", { name: "Find nearby Zonities" });
  for (const viewport of [wide, { width: 320, height: 720 }]) {
    await page.setViewportSize(viewport);
    await expect(find).toBeInViewport({ ratio: 1 });
    if (viewport.width === 320) await firstScreen(find, page);
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `customer-find-zonity-${viewport.width}`);
  }
  await find.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
  await expect(dialog.getByRole("button", { name: "Close" })).toBeFocused();
  await dialog.getByRole("radio", { name: new RegExp(locality) }).check();
  await dialog.getByRole("button", { name: "Request access" }).click();
  await expect(page.getByText(`You joined ${locality}.`)).toBeVisible();
  await page.getByRole("navigation", { name: "Customer workspace" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(miniApps.getByRole("link", { name: "Bills" })).toBeVisible();
  await expect(miniApps.getByRole("link", { name: "Water Can" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Advertisements" })).toBeVisible();
  await expect(page.getByRole("link", { name: /^Activity In progress/ })).toHaveCount(0);
});

test("standalone links respect the workspace and the selected provider's enabled offerings", async ({ page, arrange }) => {
  await arrange({});
  await page.addInitScript(() => Object.assign(window, {
    ZON_MINI_APPS: [
      { id: "private-notes", title: "Private notes", audiences: ["customer"] },
      { id: "bills", title: "Bills", audiences: ["customer", "provider"] },
      { id: "water-can", title: "Water Can", audiences: ["provider"] },
      { id: "stock-notes", title: "Stock notes", audiences: ["provider"] }
    ]
  }));
  await page.route(url => url.pathname === "/api/provider/v1/offering/operator-offerings", route => {
    expect(new URL(route.request().url()).searchParams.get("provider_id")).toBe("laundry-shop");
    return route.fulfill({ json: { offerings: [
      { slug: "water-can", name: "Water can service", provider_type: "external", enabled: true, menu_enabled: true, runnable: false,
        authorized_actions: [], participation: { status: "approved", enabled: true } },
      { slug: "bills", name: "Bills", provider_type: "internal", enabled: true, runnable: true,
        authorized_actions: ["open"], participation: { status: "approved", enabled: true } },
      { slug: "stock-notes", name: "Stock notes", provider_type: "external", enabled: true, runnable: true,
        authorized_actions: [], participation: { status: "approved", enabled: false } }
    ] } });
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/order-statistics", route => route.fulfill({
    json: { commerce_enabled: true, reporting_time_zone: "UTC", offerings: [] }
  }));
  await page.route(url => url.pathname === "/provider/mini-apps/bills/", route => route.fulfill({
    contentType: "text/html", body: "<!doctype html><title>Bills</title><h1>Standalone Bills</h1>"
  }));

  await page.goto("/app");
  const apps = page.getByRole("region", { name: "Products & services", exact: true });
  await expect(apps.getByRole("link", { name: "Private notes" })).toHaveAttribute("href", "/app/mini-apps/private-notes/");
  await expect(apps.getByRole("link", { name: "Bills" })).toHaveAttribute("href", "/app/mini-apps/bills/");
  await expect(apps.getByRole("link", { name: "Water Can" })).toHaveCount(0);

  await page.goto("/provider");
  const bills = apps.getByRole("link", { name: "Bills", exact: true });
  await expect(bills).toHaveAttribute("href", "/provider/mini-apps/bills/?provider_id=laundry-shop");
  await expect(apps.getByRole("link", { name: "Water Can", exact: true })).toHaveCount(0);
  await expect(apps.getByRole("link")).toHaveCount(2);
  await expect(page.getByRole("link", { name: "Water can service statistics" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Bills statistics" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Stock notes statistics" })).toHaveCount(0);
  for (const viewport of [{ width: 320, height: 760 }, wide]) {
    await page.setViewportSize(viewport);
    await expect(bills).toBeInViewport();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-enabled-offerings-${viewport.width}`);
  }
  await bills.click();
  await expect(page.getByRole("heading", { name: "Standalone Bills" })).toBeVisible();
});

test("shared commerce stays discoverable and orderable without mini-apps", async ({ page, arrange }) => {
  await arrange({});
  const menu = { name: "Laundry service", offering_slug: "fixture-laundry", provider_id: "terrace-laundry", provider_name: "Terrace Laundry" };
  const item = { id: "laundry-5", product_id: "wash", name: "Laundry wash", variant: "5 kg",
    price_minor: 4000, currency: "INR", provider_id: menu.provider_id, offering_slug: menu.offering_slug };
  await page.route(url => url.pathname === "/api/offering/v1/menus", route => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.get("geo_zone_id")).toBe("greenwood");
    return route.fulfill({ json: { menus: [menu], items: query.get("offering_slug") === menu.offering_slug ? [item] : [] } });
  });
  let added = false;
  await page.route(url => url.pathname === "/api/offering/v1/cart", route => {
    if (route.request().method() === "PUT") {
      expect(route.request().postDataJSON()).toMatchObject({ geo_zone_id: "greenwood", item_id: item.id, quantity: 1, version: 0 });
      added = true;
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ json: {
      version: added ? 1 : 0,
      lines: added ? [{ ...item, quantity: 1, available: true }] : [],
      groups: added ? [{ provider_id: menu.provider_id, provider_name: menu.provider_name, currency: "INR", total_minor: 4000, quote: "fixture-quote", available: true }] : []
    } });
  });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  await page.getByRole("link", { name: "Laundry service" }).click();
  await expect(page).toHaveURL(/\/app\/offerings\/fixture-laundry$/);
  await expect(page.getByRole("heading", { name: "Laundry service (by Terrace Laundry)" })).toBeVisible();
  await page.getByRole("button", { name: "Add Laundry wash 5 kg" }).click();
  await expect(page.getByRole("group", { name: "Quantity for Laundry wash 5 kg" }).getByRole("status")).toHaveText("1");
  await page.getByRole("link", { name: "Cart, 1 item", exact: true }).click();
  await expect(page.getByRole("button", { name: "Confirm order" })).toBeVisible();
  await expect(page.getByText("Laundry wash · 5 kg", { exact: true })).toBeVisible();
  await accessibility(page);
  for (const viewport of [phone, wide]) {
    await page.setViewportSize(viewport);
    await noOverflow(page);
    await capture(page, `shared-commerce-cart-${viewport.width}`);
  }
});

async function firstScreen(locator: Locator, page: Page) {
  await expect(locator).toBeVisible();
  const box = await locator.boundingBox();
  expect(box!.y).toBeGreaterThanOrEqual(0);
  const nav = await page.getByRole("navigation", { name: "Customer workspace" }).boundingBox();
  expect(box!.y + box!.height).toBeLessThanOrEqual(nav!.y);
}

for (const variant of [
  { name: "with-active-order", activeOrder: true, longName: false },
  { name: "without-active-order", activeOrder: false, longName: false },
  { name: "long-locality", activeOrder: true, longName: true }
]) {
  test(`customer home ${variant.name}`, async ({ page, arrange }) => {
    await arrange(variant);
    await page.setViewportSize(phone);
    await page.goto("/app/offerings");
    const visibleLocality = page.getByText(variant.longName ? longLocality : locality, { exact: true });
    const service = page.getByRole("link", { name: "Laundry pickup" });
    const summary = page.getByRole("complementary", { name: "Active order" });
    await expect(page.getByRole("heading", { name: "Products & services" })).toBeVisible();
    await firstScreen(visibleLocality, page);
    await firstScreen(service, page);
    const localityLink = page.getByRole("link", { name: /view My Zonities/ });
    await expect(localityLink).toHaveAttribute("href", "/app/memberships");
    expect((await localityLink.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect((await service.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    if (variant.activeOrder) {
      await expect(summary).toContainText("Accepted");
      expect((await summary.boundingBox())!.y).toBeGreaterThan((await service.boundingBox())!.y);
    } else {
      await expect(summary).toHaveCount(0);
    }
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `customer-360-${variant.name}`);
    if (process.env.UI_COMPARE && variant.name === "with-active-order") {
      await expect(page).toHaveScreenshot("customer-360.png");
    }

    if (variant.name === "long-locality") {
      await page.setViewportSize({ width: 320, height: 720 });
      await noOverflow(page);
      await firstScreen(visibleLocality, page);
      await firstScreen(service, page);
    }
    if (variant.name !== "with-active-order") return;
    for (const viewport of [{ width: 390, height: 844 }, { width: 768, height: 1024 }, wide]) {
      await page.setViewportSize(viewport);
      await noOverflow(page);
      await capture(page, `customer-${viewport.width}`);
    }
    await page.setViewportSize(phone);
    await service.focus();
    await expect(service).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/app\/offerings\/laundry$/);
    await expect(page.getByRole("heading", { name: /Laundry pickup/, level: 1 })).toBeVisible();
    await expect(visibleLocality).toBeVisible();
    await expect(page.getByText("Pickup from your doorstep")).toBeVisible();
    await capture(page, "customer-360-details");
    await page.goBack();
    await expect(service).toBeVisible();
    await expect(visibleLocality).toBeVisible();
    await summary.getByRole("link", { name: "View activity" }).click();
    await expect(page).toHaveURL(/\/app\/activity$/);
    await page.goBack();
    await localityLink.click();
    await expect(page).toHaveURL(/\/app\/memberships$/);
    await expect(page.getByRole("heading", { name: "My Zonities" })).toBeVisible();
  });
}

test("customer membership table keeps its headers and wraps a long Zonity at 320px", async ({ page, arrange }) => {
  await arrange({ multipleZones: true, longName: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/app/memberships");
  const table = page.getByRole("table", { name: "My Zonities" });
  await expect(table.getByRole("columnheader", { name: "Zonity" })).toHaveAttribute("scope", "col");
  await expect(table.getByRole("columnheader", { name: "Membership type" })).toHaveAttribute("scope", "col");
  await expect(table.getByRole("rowheader", { name: longLocality })).toHaveAttribute("scope", "row");
  await expect(table.getByRole("row").filter({ hasText: longLocality }).getByRole("cell", { name: "Resident", exact: true })).toBeVisible();
  await expect(table.getByRole("row").filter({ hasText: "East Courtyard" }).getByRole("cell", { name: "Non-resident" })).toBeVisible();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "customer-membership-table-320");
  await page.setViewportSize(wide);
  await noOverflow(page);
  await capture(page, "customer-membership-table-1440");
});

test("customer recovers the directory in the same locality", async ({ page, arrange }) => {
  await arrange({ failRead: true });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  const failure = page.getByRole("alert").filter({ hasText: "Could not load products and services" });
  await expect(failure).toBeVisible();
  await expect(page.getByText("No products or services are available", { exact: false })).toHaveCount(0);
  await accessibility(page);
  await capture(page, "customer-360-retry");
  await page.getByRole("button", { name: "Retry products and services" }).press("Enter");
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await expect(page.getByText(locality, { exact: true })).toBeVisible();
  await expect(failure).toHaveCount(0);
});

test("customer selects an eligible locality and sees only its services and active orders", async ({ page, arrange }) => {
  await arrange({ multipleZones: true, activeOrder: true });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  const laundry = page.getByRole("link", { name: "Laundry pickup" });
  await expect(page.getByText("Choose a Zonity to explore.")).toBeVisible();
  await expect(laundry).toHaveCount(0);
  await page.getByRole("combobox", { name: "Locality", exact: true }).selectOption({ label: `${locality} · Resident` });
  await expect(laundry).toBeVisible();
  const summary = page.getByRole("complementary", { name: "Active order" });
  await expect(summary).toBeVisible();
  await page.getByRole("combobox", { name: "Change locality" }).selectOption({ label: "East Courtyard · Non-resident" });
  await expect(page.getByRole("link", { name: "Home-style meals" })).toBeVisible();
  await expect(laundry).toHaveCount(0);
  await expect(summary).toHaveCount(0);
});

test("customer finds a local active order on a later Activity page and retries a failed page", async ({ page, arrange }) => {
  await arrange({ multipleZones: true, pagedActivity: "later-match", failRefresh: true });
  const reads: (string | null)[] = [];
  await page.route("**/api/offering/v1/purchases*", async route => {
    reads.push(new URL(route.request().url()).searchParams.get("cursor"));
    await route.fallback();
  });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  await page.getByRole("combobox", { name: "Locality", exact: true }).selectOption({ label: `${locality} · Resident` });
  const summary = page.getByRole("complementary", { name: "Active order" });
  const failure = page.getByRole("alert").filter({ hasText: "Could not load active order" });
  await expect(failure).toBeVisible();
  await expect(summary).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await page.getByRole("button", { name: "Retry active order" }).click();
  await expect(summary).toContainText("Laundry pickup");
  await expect(summary).toContainText("Accepted");
  expect(reads).toEqual([null, "older-receipts", "older-receipts", "oldest-active-receipt"]);
  await capture(page, "customer-later-active-order-360");
  await page.getByRole("combobox", { name: "Change locality" }).selectOption({ label: "East Courtyard · Non-resident" });
  await expect(summary).toContainText("Home-style meals");
  await expect(summary).not.toContainText("Laundry pickup");
});

test("customer keeps the active-order card hidden after exhausting history for their locality", async ({ page, arrange }) => {
  await arrange({ pagedActivity: "other-locality" });
  const lastPage = page.waitForResponse(response => response.url().endsWith("/purchases?cursor=older-receipts"));
  await page.goto("/app/offerings");
  await lastPage;
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Active order" })).toHaveCount(0);
});

test("customer skips older Activity pages when the summary confirms no active orders", async ({ page, arrange }) => {
  await arrange({ pagedActivity: "all-completed" });
  const firstPage = page.waitForResponse(response => new URL(response.url()).pathname === "/api/offering/v1/purchases");
  await page.goto("/app/offerings");
  await firstPage;
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Active order" })).toHaveCount(0);
});

test("customer sees distinct empty and offline states and reconnects", async ({ page, context, arrange }) => {
  await arrange({ empty: true });
  await page.goto("/app/offerings");
  const empty = page.getByText("No products or services are available here right now.");
  await expect(empty).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByRole("alert").filter({ hasText: "You are offline." })).toBeVisible();
  await expect(empty).toHaveCount(0);
  await context.setOffline(false);
  await expect(empty).toBeVisible();
});

test("provider handles work and recovers a failed update without leaving the queue", async ({ page, arrange }) => {
  await arrange({ failUpdate: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/work");
  const entry = page.locator("summary").filter({ hasText: "Laundry pickup" });
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { name: "Work", level: 1 })).toHaveClass("sr-only");
  await expect(page.getByRole("link", { name: "Work", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("banner").getByText(business, { exact: true })).toBeVisible();
  await expect(main.getByText(business, { exact: true })).toHaveCount(0);
  await expect(main.getByText("Business", { exact: true })).toHaveCount(0);
  await expect(entry).toContainText("Submitted");
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-360-queue");
  if (process.env.UI_COMPARE) await expect(page).toHaveScreenshot("provider-360.png");
  const offeringFilter = page.getByRole("combobox", { name: "Product or service", exact: true });
  await expect(offeringFilter).toHaveCSS("height", "44px");
  await expect(page.getByRole("combobox", { name: "Status", exact: true })).toHaveCSS("height", "44px");
  await offeringFilter.selectOption({ label: "Laundry pickup" });
  await entry.focus();
  await expect(entry).toBeFocused();
  await page.keyboard.press("Enter");
  const accept = page.getByRole("button", { name: "Accept", exact: true });
  await expect(accept).toBeVisible();
  await capture(page, "provider-360-open-order");
  await accept.click();
  await expect(page.getByRole("alert")).toContainText(/temporarily unavailable/i);
  await expect(entry).toContainText("Submitted");
  await expect(accept).toBeEnabled();
  await accept.click();
  await expect(page.getByRole("status").filter({ hasText: "Status updated." })).toHaveClass(/sr-only/);
  await expect(entry).toContainText("Accepted");
  await expect(offeringFilter).toHaveValue("laundry");
  await expect(page.getByRole("button", { name: "Mark completed" })).toBeVisible();
  await page.setViewportSize(wide);
  await noOverflow(page);
  await capture(page, "provider-1440-accepted");
});

test("provider Menus manages Water Can Zonity and customer prices", async ({ page, arrange }) => {
  await arrange();
  await page.route("**/api/provider/v1/offering/operator-offerings?**", route => route.fulfill({ json: { offerings: [{
    slug: "water-can", name: "Water Can service", provider_type: "external", menu_enabled: true, enabled: true, runnable: false,
    authorized_actions: [], version: 1, participation: { status: "approved", enabled: true }
  }] } }));
  await page.route("**/api/provider/v1/offering/menu-items?**", route => route.fulfill({ json: { items: [{
    id: "refill", product_id: "refill", name: "Water refill", variant: "20 L", provider_id: "laundry-shop",
    offering_slug: "water-can", price_minor: 3500, currency: "INR", published: true, version: 1
  }] } }));
  let failMoreZonities = true;
  await page.route("**/api/provider/v1/offering/menu-zonities?**", route => {
    const query = new URL(route.request().url()).searchParams;
    const more = query.get("offset") === "1";
    expect(Object.fromEntries(query)).toEqual({ provider_id: "laundry-shop", item_id: "refill", offset: more ? "1" : "0" });
    if (more && failMoreZonities) {
      failMoreZonities = false;
      return route.fulfill({ status: 503, json: { detail: "Could not load more Zonities." } });
    }
    return route.fulfill({ json: {
      total: 2, radius_km: 10, zonities: more
        ? [{ id: "greenwood", name: locality, distance_km: 14 }]
        : [{ id: "east", name: "East Courtyard", distance_km: 2.1 }]
    } });
  });
  const pricingCustomer = {
    order_id: "later-order", order_reference: "ab01ab01", fulfillment_details: "Leave at reception",
    currency: "INR", ordered_at: "2026-12-01T10:00:00Z"
  };
  let customersUnavailable = true;
  await page.route(url => url.pathname === "/api/provider/v1/offering/pricing-customers", route => {
    const query = new URL(route.request().url()).searchParams;
    expect(Object.fromEntries(query)).toEqual({ provider_id: "laundry-shop" });
    if (customersUnavailable) {
      customersUnavailable = false;
      return route.fulfill({ status: 503, json: { detail: "Customers are temporarily unavailable." } });
    }
    return route.fulfill({ json: { customers: [
      pricingCustomer, { ...pricingCustomer, order_id: "older-order", order_reference: "ab02ab02" }
    ] } });
  });
  let adjustment: number | null = 502;
  const adjustmentWrites: (number | null)[] = [];
  let rejectAdjustment = true;
  const pricingReads: string[] = [];
  page.on("request", request => {
    const path = new URL(request.url()).pathname;
    if (request.method() === "GET" && /\/offering\/(menu-items|pricing-customers|menu-pricing)$/.test(path)) pricingReads.push(path);
  });
  let current: number | null = 3800;
  let rejectZonityRate = true;
  let zonitySearches = 0;
  page.on("request", request => {
    if (new URL(request.url()).pathname === "/api/provider/v1/offering/menu-zonities") zonitySearches++;
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/menu-zonity-prices", route => {
    expect(Object.fromEntries(new URL(route.request().url()).searchParams)).toEqual({ provider_id: "laundry-shop", item_id: "refill" });
    return route.fulfill({ json: { overrides: current === null ? [] : [
      { geo_zone_id: "greenwood", name: locality, amount_minor: current, currency: "INR", editable: true }
    ] } });
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/menu-pricing", route => {
    if (route.request().method() === "PUT") {
      const body = route.request().postDataJSON();
      if (body.order_id) {
        expect(body.provider_id).toBe("laundry-shop");
        expect(body.order_id).toBe("older-order");
        if (rejectAdjustment) {
          rejectAdjustment = false;
          return route.fulfill({ status: 503, json: { detail: "Could not save the adjustment. Try again." } });
        }
        adjustment = body.amount_minor;
        adjustmentWrites.push(body.amount_minor);
        return route.fulfill({ status: 204 });
      }
      expect(body).toEqual({ provider_id: "laundry-shop", item_id: "refill", geo_zone_id: "greenwood", amount_minor: body.amount_minor });
      if (rejectZonityRate) {
        rejectZonityRate = false;
        return route.fulfill({ status: 503, json: { detail: "Could not save the Zonity price. Try again." } });
      }
      current = body.amount_minor;
      return route.fulfill({ status: 204 });
    }
    const query = new URL(route.request().url()).searchParams;
    if (query.has("order_id")) {
      expect(query.get("provider_id")).toBe("laundry-shop");
      expect(["later-order", "older-order"]).toContain(query.get("order_id"));
      return route.fulfill({ json: { amount_minor: adjustment, currency: "INR" } });
    }
    expect(Object.fromEntries(query)).toEqual({ provider_id: "laundry-shop", item_id: "refill", geo_zone_id: "greenwood" });
    return route.fulfill({ json: { amount_minor: current, currency: "INR", default_price_minor: 3500 } });
  });

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/provider/menus");
  await page.getByRole("button", { name: /Water refill/ }).first().click();
  const trigger = page.getByRole("button", { name: "Zonity price for Water refill · 20 L" });
  await trigger.click();
  const dialog = page.getByRole("dialog", { name: "Zonity prices", exact: true });
  const title = dialog.getByRole("heading", { name: "Zonity prices", exact: true });
  const subtitle = dialog.getByText("Water refill · 20 L", { exact: true });
  await expect(dialog).toHaveAccessibleDescription("Water refill · 20 L");
  await expect(subtitle).toHaveCSS("font-size", "16px");
  await expect(subtitle).toHaveCSS("font-weight", "400");
  expect((await subtitle.boundingBox())!.y).toBeGreaterThan((await title.boundingBox())!.y);
  const table = dialog.getByRole("table", { name: "Saved Zonity prices" });
  const edit = table.getByRole("button", { name: `Manage price for ${locality}` });
  const price = dialog.getByRole("spinbutton", { name: "Price per can (INR)" });
  const saveZonityRate = dialog.getByRole("button", { name: "Save rate" });
  await expect(table.getByRole("columnheader")).toHaveText(["Zonity", "Price"]);
  await expect(table.getByRole("cell")).toHaveText("₹38.00");
  await expect(dialog.getByRole("searchbox")).toHaveCount(0);
  expect(zonitySearches).toBe(0);
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-water-zonity-price");
  await edit.click();
  await expect(price).toHaveValue("38");
  await dialog.getByRole("button", { name: "Back to prices" }).click();
  await expect(edit).toBeFocused();
  await edit.press("Enter");
  await price.fill("40");
  await saveZonityRate.click();
  await expect(dialog.getByRole("alert")).toHaveText("Could not save the Zonity price. Try again.");
  await expect(price).toHaveValue("40");
  await saveZonityRate.click();
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
  expect(current).toBe(4000);

  await page.setViewportSize(wide);
  await trigger.click();
  await expect(table.getByRole("cell")).toHaveText("₹40.00");
  await accessibility(page);
  await capture(page, "provider-1440-water-zonity-price");
  await edit.click();
  await dialog.getByRole("button", { name: "Use base price" }).click();
  await expect(dialog).toHaveCount(0);
  expect(current).toBeNull();
  await trigger.click();
  await expect(dialog.getByText("No Zonity price overrides yet.")).toBeVisible();
  await dialog.getByRole("button", { name: "Add Zonity price", exact: true }).click();
  await expect(dialog.getByRole("searchbox")).toHaveCount(0);
  await expect(dialog.getByRole("combobox", { name: "Zonity", exact: true })).toHaveCount(0);
  const choices = dialog.getByRole("list", { name: "Zonities available for pricing" });
  const more = dialog.getByRole("button", { name: "More Zonities" });
  await expect(choices.getByRole("button")).toHaveText(["East Courtyard2.1 km"]);
  await expect(price).toHaveCount(0);
  await more.click();
  await expect(dialog.getByRole("alert")).toHaveText("Could not load more Zonities.");
  await expect(choices.getByRole("button", { name: /East Courtyard/ })).toBeVisible();
  await more.click();
  await expect(choices.getByRole("button")).toHaveText(["East Courtyard2.1 km", locality + "14 km"]);
  await expect(more).toHaveCount(0);
  const choice = choices.getByRole("button", { name: new RegExp(locality) });
  await expect(choice).toHaveCSS("min-block-size", "44px");
  for (const viewport of [{ width: 320, height: 720 }, wide]) {
    await page.setViewportSize(viewport);
    await noOverflow(page);
    await accessibility(page);
    await capture(page, "provider-water-zonity-choices-" + viewport.width);
  }
  await choice.press("Enter");
  const selectedZonity = dialog.getByRole("heading", { name: locality, exact: true });
  await expect(selectedZonity).toBeFocused();
  await dialog.getByRole("button", { name: "Back to Zonities" }).click();
  await expect(choices.getByRole("button")).toHaveCount(2);
  await choice.click();
  await expect(price).toHaveValue("");
  await price.fill("41");
  await saveZonityRate.click();
  await expect(dialog).toHaveCount(0);
  expect(current).toBe(4100);
  await trigger.click();
  await expect(table.getByRole("cell")).toHaveText("₹41.00");
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
  await page.setViewportSize({ width: 320, height: 720 });

  const pricingTrigger = page.getByRole("button", { name: "Customer pricing", exact: true });
  const waterMenu = page.getByRole("listitem").filter({ has: pricingTrigger });
  await pricingTrigger.click();
  const customerPricing = page.getByRole("dialog", { name: "Customer pricing" });
  const customer = customerPricing.getByRole("combobox", { name: "Customer", exact: true });
  const amount = customerPricing.getByRole("spinbutton", { name: "Adjustment per can (INR)" });
  await expect(customerPricing.getByRole("searchbox")).toHaveCount(0);
  await expect(customerPricing.getByRole("button", { name: "Search", exact: true })).toHaveCount(0);
  await customerPricing.getByRole("button", { name: "Retry customers" }).click();
  await expect(customer).toHaveValue("");
  await expect(customer.getByRole("option")).toHaveText(["Choose a customer", /^Order AB01AB01/, /^Order AB02AB02/]);
  await expect(amount).toHaveCount(0);
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-water-customer-picker");
  await customer.selectOption("later-order");
  await expect(amount).toHaveValue("5.02");
  await amount.press("ArrowUp");
  await expect(amount).toHaveValue("6.02");
  await amount.press("ArrowDown");
  await expect(amount).toHaveValue("5.02");
  await customer.selectOption("older-order");
  await expect(amount).toHaveValue("5.02");
  await amount.fill("-5.25");
  await amount.press("ArrowUp");
  await expect(amount).toHaveValue("-4.25");
  const readsBeforeSave = pricingReads.length;
  const saveRate = customerPricing.getByRole("button", { name: "Save rate" });
  await saveRate.click();
  await expect(customerPricing.getByRole("alert")).toHaveText("Could not save the adjustment. Try again.");
  await expect(amount).toHaveValue("-4.25");
  await saveRate.click();
  await expect(customerPricing).toHaveCount(0);
  const menuStatus = waterMenu.getByRole("status").filter({ hasText: /\S/ });
  await expect(menuStatus).toHaveCount(0);
  await expect(pricingTrigger).toBeFocused();
  expect(pricingReads).toHaveLength(readsBeforeSave);
  expect(adjustmentWrites).toEqual([-425]);
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-water-customer-pricing");
  await page.setViewportSize(wide);
  await noOverflow(page);
  await capture(page, "provider-1440-water-customer-pricing");
  await pricingTrigger.click();
  await expect(customer).toHaveValue("");
  await capture(page, "provider-1440-water-customer-picker");
  await customer.selectOption("older-order");
  await expect(amount).toHaveValue("-4.25");
  await customerPricing.getByRole("button", { name: "Remove adjustment" }).click();
  await expect(customerPricing).toHaveCount(0);
  await expect(menuStatus).toHaveCount(0);
  expect(adjustmentWrites).toEqual([-425, null]);
});

test("provider adjusts the first submitted Water Can order before accepting", async ({ page, arrange }) => {
  await arrange();
  let order = {
    id: "first-water-order", purchase_id: "water-first", provider_id: "laundry-shop", offering_slug: "water-can", offering_name: "Water Can",
    status: "submitted", currency: "INR", total_minor: 8000, created_at: "2026-12-01T10:00:00Z",
    lines: [{ line_number: 1, offering_name: "Water can · 25 L", quantity: 2, unit_price_minor: 4000, line_total_minor: 8000 }]
  };
  const key = { provider_id: order.provider_id, order_id: order.id };
  let workReads = 0;
  let failSave = true;
  await page.route(url => url.pathname === "/api/provider/v1/offering/work", route => {
    if (route.request().method() === "PATCH") {
      expect(route.request().postDataJSON()).toEqual({ ...key, status: "submitted", next_status: "accepted" });
      expect(order.total_minor).toBe(9000);
      order = { ...order, status: "accepted" };
      return route.fulfill({ status: 204 });
    }
    workReads++;
    return route.fulfill({ json: { orders: [order] } });
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/menu-pricing", route => {
    if (route.request().method() === "GET") {
      expect(Object.fromEntries(new URL(route.request().url()).searchParams)).toEqual(key);
      return route.fulfill({ json: { currency: "INR", amount_minor: null } });
    }
    expect(route.request().postDataJSON()).toEqual({ ...key, amount_minor: 500 });
    if (failSave) {
      failSave = false;
      return route.fulfill({ status: 503, json: { detail: "Temporarily unavailable" } });
    }
    order = { ...order, total_minor: 9000, lines: [{ ...order.lines[0], unit_price_minor: 4500, line_total_minor: 9000 }] };
    return route.fulfill({ status: 204 });
  });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/provider/work");
  const card = page.locator(".order-receipt");
  await card.locator("summary").click();
  await expect(card.getByText("Submitted", { exact: true })).toBeVisible();
  await expect(card.getByRole("button", { name: "Acknowledge", exact: true })).toHaveCount(0);
  await expect(card.getByRole("button", { name: "Accept", exact: true })).toBeEnabled();
  const adjustment = card.getByRole("button", { name: "Customer adjustment" });
  await adjustment.click();
  const dialog = page.getByRole("dialog", { name: "Customer adjustment" });
  await expect(dialog.getByRole("combobox")).toHaveCount(0);
  const amount = dialog.getByRole("spinbutton", { name: "Adjustment per can (INR)" });
  await expect(amount).toHaveValue("0");
  await amount.fill("5");
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-first-order-adjustment");
  const save = dialog.getByRole("button", { name: "Save rate" });
  await save.click();
  await expect(dialog.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(amount).toHaveValue("5");
  const readsBeforeSave = workReads;
  await save.click();
  await expect(dialog).toHaveCount(0);
  await expect(card.getByText(/45\.00 per can/)).toBeVisible();
  await expect(card.locator("strong").filter({ hasText: "₹90.00" })).toBeVisible();
  expect(workReads).toBe(readsBeforeSave + 1);
  await expect(adjustment).toBeFocused();
  await page.setViewportSize(wide);
  await capture(page, "provider-1440-first-order-adjusted");
  await card.getByRole("button", { name: "Accept", exact: true }).click();
  await expect(card.getByText("Accepted", { exact: true })).toBeVisible();
});

test("provider can confirm ordered Water Can quantities without editing", async ({ page, arrange }) => {
  await arrange();
  const order = {
    id: "water-order", purchase_id: "water-receipt", provider_id: "laundry-shop", offering_slug: "water-can", offering_name: "Water Can",
    status: "accepted", currency: "INR", total_minor: 11000, created_at: "2026-12-01T10:00:00Z",
    lines: [
      { line_number: 1, offering_name: "Refill 10 L", quantity: 2, unit_price_minor: 3000, line_total_minor: 6000 },
      { line_number: 2, offering_name: "Refill 25 L", quantity: 1, unit_price_minor: 5000, line_total_minor: 5000 }
    ]
  };
  const submissions: unknown[] = [];
  await page.route(url => url.pathname === "/api/provider/v1/offering/work", route => {
    if (route.request().method() === "PATCH") {
      submissions.push(route.request().postDataJSON());
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ json: { orders: submissions.length ? [] : [order] } });
  });
  const narrow = { width: 320, height: 800 };
  await page.setViewportSize(narrow);
  await page.goto("/provider/work");
  await page.locator("summary").filter({ hasText: "Water Can" }).click();
  await page.getByRole("button", { name: "Mark completed" }).click();
  const confirm = page.getByRole("button", { name: "Confirm delivery" });
  await expect(page.getByRole("spinbutton", { name: "Refill 10 L (2 ordered)" })).toHaveValue("2");
  await expect(page.getByRole("spinbutton", { name: "Refill 25 L (1 ordered)" })).toHaveValue("1");
  await expect(page.getByText(/Final charge.*110\.00/)).toBeVisible();
  for (const viewport of [narrow, wide]) {
    await page.setViewportSize(viewport);
    await confirm.scrollIntoViewIfNeeded();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-${viewport.width}-water-delivery-defaults`);
  }
  await confirm.click();
  await expect(page.getByRole("status").filter({ hasText: "Status updated." })).toHaveClass(/sr-only/);
  await expect(confirm).toHaveCount(0);
  expect(submissions).toEqual([{
    provider_id: order.provider_id, order_id: order.id, status: "accepted", next_status: "fulfilled",
    delivered_lines: [{ line_number: 1, quantity: 2 }, { line_number: 2, quantity: 1 }]
  }]);
});

test("provider settles extra Water Can deliveries at the saved rate for Work, Activity and khata", async ({ page, arrange }) => {
  await arrange();
  let order = {
    id: "water-order", purchase_id: "water-receipt", provider_id: "laundry-shop", offering_slug: "water-can", offering_name: "Water Can",
    status: "accepted", currency: "INR", total_minor: 6000, created_at: "2026-12-01T10:00:00Z",
    lines: [{ line_number: 1, offering_name: "Refill 10 L", quantity: 2, unit_price_minor: 3000, line_total_minor: 6000 }]
  };
  let completed = false;
  const deliveredCount = 3;
  const deliveryCharge = 10500;
  const delivered = () => ({
    total_minor: deliveryCharge, delivered_total_minor: deliveryCharge,
    lines: [{ ...order.lines[0], quantity: deliveredCount, delivered_quantity: deliveredCount,
      ordered_quantity: order.lines[0].quantity, line_total_minor: deliveryCharge }]
  });
  const later = { ...order, id: "later-order", purchase_id: "later-receipt", status: "declined" };
  let paid = 0;
  let failJuly = true;
  await page.route(url => url.pathname === "/api/provider/v1/offering/water-khata", route => {
    if (route.request().method() === "POST") {
      expect(route.request().postDataJSON()).toEqual({ provider_id: order.provider_id, order_id: order.id, amount_minor: 1025, reference: "" });
      expect(route.request().headers()["idempotency-key"]).toBeTruthy();
      paid = 1025;
      return route.fulfill({ status: 204 });
    }
    const current = "2026-08";
    const month = new URL(route.request().url()).searchParams.get("month") || current;
    if (month === "2026-07" && failJuly) {
      failJuly = false;
      return route.fulfill({ status: 503, json: {} });
    }
    return route.fulfill({ json: { month, current_month: current, accounts: month === current ? [{
      provider_id: order.provider_id, provider_name: business, currency: "INR", cans: deliveredCount, opening_minor: 0,
      charges_minor: deliveryCharge, payments_minor: paid, balance_minor: deliveryCharge - paid
    }] : [] } });
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/work", route => {
    if (route.request().method() === "PATCH") {
      expect(route.request().postDataJSON()).toEqual({
        provider_id: order.provider_id, order_id: order.id, status: "accepted", next_status: "fulfilled",
        delivered_lines: [{ line_number: 1, quantity: deliveredCount }]
      });
      order = { ...order, status: "fulfilled" };
      completed = true;
      return route.fulfill({ status: 204 });
    }
    const status = new URL(route.request().url()).searchParams.get("status");
    const orders = [{ ...order, ...(completed ? delivered() : {}) }, later];
    return route.fulfill({ json: { orders: orders.filter(item =>
      !status || item.status === status || (status === "open" && item.status === "accepted")) } });
  });
  await page.route(url => url.pathname === "/api/offering/v1/purchases", route => {
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    if (completed) return route.fulfill({ json: { orders: [{ ...order, ...delivered() }, {
      ...order, id: "short-order", purchase_id: "short-receipt", total_minor: 7000, delivered_total_minor: 7000,
      lines: [{ ...order.lines[0], quantity: 2, delivered_quantity: 2, ordered_quantity: 3, line_total_minor: 7000 }]
    }] } });
    return route.fulfill({ json: cursor ? { orders: [order] } : { orders: [later], next_cursor: "earlier-orders" } });
  });
  await page.goto("/app/activity");
  await page.getByRole("button", { name: "More orders" }).click();
  const earlier = page.locator(".order-receipt").filter({ hasText: "Order WATER-RE" });
  await earlier.locator("summary").click();
  await expect(earlier.getByText(/2 × Refill 10 L · .*30\.00 per can/)).toBeVisible();
  order = { ...order, total_minor: 7000, lines: [{ ...order.lines[0], unit_price_minor: 3500, line_total_minor: 7000 }] };
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(earlier.getByText(/2 × Refill 10 L · .*35\.00 per can/)).toBeVisible();
  await expect(earlier.locator("strong").filter({ hasText: /70\.00/ })).toBeVisible();
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/provider/work");
  const original = page.locator(".order-receipt").filter({ hasText: "Order WATER-RE" });
  const next = page.locator(".order-receipt").filter({ hasText: "Order LATER-RE" });
  const status = page.getByRole("combobox", { name: "Status" });
  await expect(status).toHaveValue("open");
  await expect(original).toBeVisible();
  await expect(next).toHaveCount(0);
  await original.locator("summary").click();
  await expect(original.getByText(/2 × Refill 10 L · .*35\.00 per can/)).toBeVisible();
  await expect(original.locator("strong").filter({ hasText: /70\.00/ })).toBeVisible();
  await page.getByRole("button", { name: "Mark completed" }).click();
  const count = page.getByRole("spinbutton", { name: "Refill 10 L (2 ordered)" });
  await expect(count).toHaveValue("2");
  await count.clear();
  await page.getByRole("button", { name: "Confirm delivery" }).click();
  await expect(count).toHaveValue("");
  expect(await count.evaluate(input => (input as HTMLInputElement).validity.valueMissing)).toBe(true);
  await count.fill("0");
  await page.getByRole("button", { name: "Confirm delivery" }).click();
  await expect(page.getByText("Enter at least one delivered can.")).toBeVisible();
  await count.fill(String(deliveredCount));
  await expect(page.getByText(/Final charge.*105\.00/)).toBeVisible();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-water-delivery");
  await page.getByRole("button", { name: "Confirm delivery" }).click();
  await expect(original).toHaveCount(0);
  await status.selectOption("");
  await expect(next).toBeVisible();
  await expect(original.getByRole("button", { name: "Customer adjustment" })).toHaveCount(0);
  await expect(next.getByRole("button", { name: "Customer adjustment" })).toHaveCount(0);
  await original.locator("summary").click();
  await expect(page.getByText(/Refill 10 L · 2 ordered · 3 delivered · .*35\.00 per can/)).toBeVisible();
  await expect(page.getByText("Delivery charge")).toBeVisible();
  await page.setViewportSize(wide);
  await capture(page, "provider-1440-water-delivered");
  const openKhata = page.getByRole("button", { name: "Customer khata" });
  await openKhata.click();
  const khata = page.getByRole("dialog", { name: "Customer khata" });
  await expect(khata.getByRole("button", { name: "Close" })).toBeFocused();
  const month = khata.getByRole("combobox", { name: "Month" });
  const year = khata.getByRole("spinbutton", { name: "Year" });
  await expect(khata.getByRole("heading", { name: "August 2026" })).toBeVisible();
  await expect(khata.getByText("₹105.00", { exact: true }).first()).toBeVisible();
  await expect(khata.getByRole("button", { name: "Show month" })).toHaveCount(0);
  await page.setViewportSize({ width: 320, height: 720 });
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-320-water-khata");
  await month.selectOption("07");
  await expect(month).toHaveValue("07");
  await expect(khata.getByRole("heading", { name: "August 2026" })).toHaveCount(0);
  await khata.getByRole("button", { name: "Retry customer khata" }).click();
  await expect(khata.getByRole("heading", { name: "July 2026" })).toBeVisible();
  await expect(khata.getByText("No Water Can khata activity for this period.")).toBeVisible();
  await expect(khata.getByRole("button", { name: "Record payment" })).toHaveCount(0);
  await year.press("ArrowDown");
  await expect(khata.getByRole("heading", { name: "July 2025" })).toBeVisible();
  await expect(year).toBeFocused();
  await month.selectOption("12");
  await expect(khata.getByRole("heading", { name: "December 2025" })).toBeVisible();
  await year.fill("2026");
  await year.press("Enter");
  await expect(month).toHaveValue("08");
  await expect(khata.getByRole("heading", { name: "August 2026" })).toBeVisible();
  await page.setViewportSize(wide);
  const payment = khata.getByRole("spinbutton", { name: "Payment amount (INR)" });
  await expect(payment).toBeEnabled();
  await payment.press("ArrowUp");
  await expect(payment).toHaveValue("1");
  await payment.fill("10.25");
  await khata.getByRole("button", { name: "Record payment" }).click();
  await expect(khata.getByText(/94\.75/)).toBeVisible();
  await capture(page, "provider-1440-water-khata");
  await expect(khata.getByRole("button", { name: "Close" })).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(openKhata).toBeFocused();

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/app/activity");
  await expect(page.getByText("3 cans delivered", { exact: true })).toBeVisible();
  await earlier.locator("summary").click();
  await expect(earlier.getByText(/Refill 10 L · 2 ordered · 3 delivered · .*35\.00 per can/)).toBeVisible();
  await expect(earlier.getByText("Delivery charge")).toBeVisible();
  await expect(earlier.getByText("₹105.00", { exact: true }).last()).toBeVisible();
  const short = page.locator(".order-receipt").filter({ hasText: "Order SHORT-RE" });
  await short.locator("summary").click();
  await expect(short.getByText(/Refill 10 L · 3 ordered · 2 delivered · .*35\.00 per can/)).toBeVisible();
  await expect(short.getByText("₹70.00", { exact: true }).last()).toBeVisible();
  await noOverflow(page);
  await capture(page, "customer-320-water-delivered");
});

test("provider Work can open and page orders during an offering-service upgrade", async ({ page, arrange }) => {
  await arrange();
  const order = {
    id: "old-order", purchase_id: "first-order", provider_id: "laundry-shop", offering_slug: "water-can", offering_name: "Water Can",
    status: "fulfilled", currency: "INR", total_minor: 6000, created_at: "2026-12-01T10:00:00Z", lines: []
  };
  await page.route(url => url.pathname === "/api/provider/v1/offering/work", route => {
    const query = new URL(route.request().url()).searchParams;
    if (query.get("status") === "open") return route.fulfill({ status: 400, json: { detail: "Invalid status" } });
    return route.fulfill({ json: query.get("cursor")
      ? { orders: [{ ...order, id: "second-order", purchase_id: "older-order" }] }
      : { orders: [order], next_cursor: "history-cursor" } });
  });
  await page.goto("/provider/work");
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("");
  await expect(page.getByText("Order FIRST-OR")).toBeVisible();
  await page.getByRole("button", { name: "More orders" }).click();
  await expect(page.getByText("Order OLDER-OR")).toBeVisible();
});

test("provider offerings show readable access badges alongside switches", async ({ page, arrange }) => {
  await arrange();
  const offering = { menu_enabled: true, enabled: true, runnable: false, authorized_actions: [], version: 1 };
  await page.route(url => url.pathname === "/api/provider/v1/offering/operator-offerings", route => route.fulfill({ json: {
    offerings: [
      { ...offering, slug: "laundry", name: "Laundry pickup", participation: { status: "approved", enabled: true } },
      { ...offering, slug: "repairs", name: "On-site appliance repairs and maintenance", participation: { status: "pending", enabled: false } },
      { ...offering, slug: "meals", name: "Home-style meals", authorized_actions: ["request"] }
    ]
  } }));
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/provider/offerings");
  const main = page.getByRole("main");
  const active = main.getByRole("listitem").filter({ hasText: "Laundry pickup" });
  await expect(active.getByText("Active", { exact: true })).toHaveClass(/workspace-status--success/);
  await expect(active.getByRole("switch")).toBeChecked();
  const pending = main.getByRole("listitem").filter({ hasText: "On-site appliance repairs" });
  await expect(pending.getByText("Pending review")).toHaveClass(/workspace-status--warning/);
  await expect(pending.getByRole("switch")).toBeDisabled();
  const notRequested = main.getByRole("listitem").filter({ hasText: "Home-style meals" });
  await expect(notRequested.getByText("Approval required")).toHaveClass(/workspace-status--neutral/);
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-offering-badges-320");
  await page.setViewportSize(wide);
  await noOverflow(page);
  await capture(page, "provider-offering-badges-1440");
});

test("provider profile keeps read-only fields sized and keyboard-focusable", async ({ page, arrange }) => {
  await arrange({ readOnly: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/provider/profile");
  const name = page.getByRole("textbox", { name: "Name", exact: true });
  const description = page.getByRole("textbox", { name: "Description (optional)" });
  await expect(name).toHaveValue(business);
  await expect(name).toHaveCSS("height", "44px");
  await expect(name).toHaveAttribute("readonly", "");
  await expect(name).toHaveCSS("background-color", "rgba(234, 217, 198, 0.48)");
  await expect(description).toHaveAttribute("readonly", "");
  await name.focus();
  await expect(name).toBeFocused();
  await expect(name).toHaveCSS("outline-color", "rgb(73, 109, 80)");
  await expect(page.getByRole("button", { name: "Save provider profile" })).toHaveCount(0);
  await noOverflow(page);
  await capture(page, "provider-read-only-controls-320");
});

test("provider stays scoped when switching businesses and read-only roles", async ({ page, arrange }) => {
  await arrange({ multipleBusinesses: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/work");
  const selector = page.getByRole("combobox", { name: "Provider", exact: true });
  const firstOrder = page.locator("summary").filter({ hasText: "Laundry pickup" });
  await expect(firstOrder).toHaveCount(0);
  await selector.selectOption({ label: business });
  await firstOrder.click();
  await expect(page.getByRole("button", { name: "Accept", exact: true })).toBeVisible();
  await selector.selectOption({ label: "East Courtyard Kitchen" });
  await expect(firstOrder).toHaveCount(0);
  const secondOrder = page.locator("summary").filter({ hasText: "Home-style meals" });
  await secondOrder.click();
  await expect(page.getByText("You can view orders for this business.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Accept", exact: true })).toHaveCount(0);
  await noOverflow(page);
});

test("provider retry distinguishes load failure from a confirmed empty queue", async ({ page, arrange }) => {
  await arrange({ failRead: true, empty: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/work");
  await expect(page.getByRole("alert").filter({ hasText: "Could not load work" })).toBeVisible();
  await expect(page.getByText("No work orders yet.")).toHaveCount(0);
  await page.getByRole("button", { name: "Retry work" }).click();
  await expect(page.getByText("No work orders yet.")).toBeVisible();
});

test("showcase renders real primitives and exercises shared recovery states", async ({ page, arrange }) => {
  await arrange();
  await page.setViewportSize(phone);
  await page.goto("/ui-showcase/");
  const opener = page.getByRole("button", { name: "Open dialog" });
  await capture(page, "showcase-360", { fullPage: true });
  await page.setViewportSize(wide);
  await capture(page, "showcase-1440", { fullPage: true });
  if (process.env.UI_COMPARE) await expect(page).toHaveScreenshot("showcase-1440.png", { fullPage: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await noOverflow(page);
  await accessibility(page);
  const updates = page.getByRole("checkbox", { name: "Send order updates" });
  await updates.press("Space");
  await expect(updates).not.toBeChecked();
  await opener.click();
  await expect(page.getByRole("dialog", { name: "Choose a locality" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  const failedRead = page.getByRole("region", { name: "Failed read" });
  await failedRead.getByRole("button", { name: "Retry work" }).click();
  await expect(failedRead.getByRole("status")).toHaveText("Loaded work.");
  await expect(failedRead.getByRole("heading")).toBeFocused();
  const offline = page.getByRole("region", { name: "Offline" });
  await offline.getByRole("button", { name: "Retry services" }).press("Enter");
  await expect(offline.getByRole("status")).toHaveText("Loaded services.");

  const rejected = page.getByRole("region", { name: "Write rejected" });
  const instructions = rejected.getByRole("textbox", { name: "Pickup instructions" });
  await expect(instructions).toHaveValue("Collect from the reception desk.");
  await instructions.fill("Ring the bell at reception.");
  await rejected.getByRole("button", { name: "Save instructions" }).click();
  await expect(rejected.getByRole("status")).toHaveText("Instructions saved.");
  await expect(instructions).toHaveValue("Ring the bell at reception.");

  const conflict = page.getByRole("region", { name: "Version conflict" });
  const save = conflict.getByRole("button", { name: "Save pickup point" });
  await expect(save).toBeDisabled();
  await conflict.getByRole("button", { name: "Use latest version" }).click();
  await expect(conflict.getByRole("textbox")).toHaveValue("Entrance B");
  await expect(conflict.getByRole("textbox")).toBeFocused();
  await save.click();
  await expect(conflict.getByRole("status")).toHaveText("Pickup point saved.");

  const confirmed = page.getByRole("region", { name: "Saved with a failed refresh" });
  const coverage = confirmed.getByRole("switch");
  await expect(coverage).toBeChecked();
  await expect(coverage).toBeDisabled();
  await expect(confirmed.getByRole("status").filter({ hasText: "Coverage saved." })).toHaveText("Coverage saved.");
  await confirmed.getByRole("button", { name: "Retry coverage" }).click();
  await expect(coverage).toBeEnabled();
  await expect(coverage).toBeChecked();
  await expect(page.getByRole("region", { name: "Read-only access" }).getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await noOverflow(page);
  await capture(page, "showcase-320-recovered", { fullPage: true });
});
