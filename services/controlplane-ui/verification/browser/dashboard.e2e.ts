import { readFileSync } from "node:fs";
import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

test.use({ hasTouch: true });

for (const width of [320, 1440]) {
  test(`provider opens Water Can orders directly from the dashboard at ${width}px`, async ({ page, arrange }) => {
    await arrange({ multipleBusinesses: true });
    const providerID = "laundry-shop";
    const offering = { slug: "water-can", name: "Water Can", menu_enabled: true, enabled: true, participation: { status: "approved", enabled: true } };
    const order = {
      id: "water-order", purchase_id: "WATER-101", provider_id: providerID, provider_name: "Greenwood Laundry",
      geo_zone_id: "greenwood", offering_slug: offering.slug, offering_name: offering.name,
      status: "submitted", currency: "INR", total_minor: 4000, created_at: "2026-12-10T05:30:00Z",
      lines: [{ line_number: 1, offering_name: "Drinking water can", quantity: 1, unit_price_minor: 4000, line_total_minor: 4000 }]
    };
    await page.route("**/api/provider/v1/offering/operator-offerings?*", route => route.fulfill({ json: { offerings: [offering] } }));
    await page.route("**/api/provider/v1/offering/order-statistics?*", route => route.fulfill({
      json: { commerce_enabled: true, reporting_time_zone: "UTC", offerings: [{
        catalog_slug: offering.slug, received_today: 1, received_this_month: 1, total: 1,
        by_status: { submitted: 1, acknowledged: 0, accepted: 0, fulfilled: 0, declined: 0, cancelled: 0 }
      }] }
    }));
    const activityAPI = "/api/provider/v1/offering/work";
    await page.route(url => url.pathname === activityAPI, route => route.fulfill({ json: { orders: [order] } }));
    await page.setViewportSize({ width, height: 800 });
    const dashboard = `/provider?provider_id=${providerID}`;
    await page.goto(dashboard);

    const tile = page.getByRole("region", { name: "Products & services" }).getByRole("link", { name: "Water Can", exact: true });
    const activityCard = page.getByRole("link", { name: /^Activity Pending/ });
    await expect(activityCard).toHaveAttribute("href", `/provider/work?provider_id=${providerID}`);
    await capture(page, `provider-dashboard-activity-${width}`);
    const request = page.waitForRequest(url => new URL(url.url()).pathname === activityAPI);
    if (width === 320) await tile.tap();
    else await tile.press("Enter");
    const query = new URL((await request).url()).searchParams;
    expect(query.get("provider_id")).toBe(providerID);
    expect(query.get("offering_slug")).toBe(offering.slug);
    expect(query.get("status")).toBe("open");
    await expect(page.getByRole("navigation", { name: "Provider workspace" }).getByRole("link", { name: "Activity" })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("combobox", { name: "Product or service" })).toHaveValue(offering.slug);
    await page.locator("summary").filter({ hasText: "Water Can" }).click();
    await expect(page.getByRole("button", { name: "Accept", exact: true })).toBeVisible();
    await expect(page.getByText(/₹40\.00 per can/)).toBeVisible();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-water-can-activity-${width}`);

    await page.goBack();
    await expect(tile).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`${providerID}$`));
    await page.goto(`/provider/dashboard/water-can?provider_id=${providerID}&status=submitted`);
    await expect(page).toHaveURL(/\/provider\/work\?provider_id=laundry-shop&status=submitted&offering=water-can$/);
    await expect(page.getByRole("combobox", { name: "Status", exact: true })).toHaveValue("submitted");
    await page.goBack();
    await expect(tile).toBeVisible();
  });
}

test("member dashboard keeps ongoing activity above swipeable advertisements and expandable service tiles", async ({ page, arrange }) => {
  await arrange({ activeOrder: true });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => Object.assign(window, {
    ZON_MINI_APPS: ["Water Can", "Bills", "Laundry pickup", "Repairs", "Home meals", "Cleaning", "Groceries"]
      .map(title => ({ id: title.toLowerCase().replaceAll(" ", "-"), title, audiences: ["customer"] }))
  }));
  await page.setViewportSize({ width: 320, height: 760 });
  await page.clock.install();
  await page.goto("/app");

  const activity = page.getByRole("link", { name: /^Activity In progress/ });
  const advertisements = page.getByRole("region", { name: "Advertisements" });
  const services = page.getByRole("region", { name: "Products & services", exact: true });
  const water = advertisements.getByRole("button", { name: "Show Water can delivery" });
  const bills = advertisements.getByRole("button", { name: "Show Bills" });
  await expect(activity).toBeVisible();
  await expect(water).toHaveAttribute("aria-current", "true");
  await expect(advertisements.getByRole("link", { name: "Water can delivery" })).toHaveAttribute("href", "/app/offerings/water-can?zone_id=greenwood");
  expect((await activity.boundingBox())!.y).toBeLessThan((await advertisements.boundingBox())!.y);

  await page.clock.runFor(7600);
  await expect(bills).toHaveAttribute("aria-current", "true");
  await water.press("Enter");
  await expect(water).toHaveAttribute("aria-current", "true");
  await expect(advertisements.getByRole("button", { name: "Resume ad rotation" })).toBeVisible();

  const track = await advertisements.locator(".dashboard-advertisement__track").boundingBox();
  const session = await page.context().newCDPSession(page);
  const y = Math.round(track!.y + track!.height / 2);
  const start = Math.round(track!.x + track!.width - 16);
  await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x: start, y }] });
  for (const distance of [20, 60, 110, 160, 205]) {
    await session.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x: start - distance, y }] });
  }
  await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  await expect(bills).toHaveAttribute("aria-current", "true");
  await session.detach();

  const links = services.getByRole("link");
  await expect(links).toHaveCount(6);
  const boxes = await Promise.all([links.nth(0), links.nth(1), links.nth(2)].map(link => link.boundingBox()));
  expect(boxes.map(box => box!.y)).toEqual([boxes[0]!.y, boxes[0]!.y, boxes[0]!.y]);
  expect(boxes.every(box => box && Math.min(box.width, box.height) >= 44)).toBe(true);
  await services.getByRole("button", { name: "Show all" }).press("Enter");
  await expect(links).toHaveCount(7);
  await expect(services.getByRole("button", { name: "Show less" })).toBeFocused();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "member-dashboard-320");
});

test("member dashboard leads with advertisements when orders are complete and honors reduced motion", async ({ page, arrange }) => {
  await arrange({ journey: "activity" });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.clock.install();
  await page.goto("/app");
  const advertisements = page.getByRole("region", { name: "Advertisements" });
  await expect(advertisements.getByRole("link", { name: "Water can delivery" })).toBeVisible();
  await expect(page.getByRole("link", { name: /^Activity In progress/ })).toHaveCount(0);
  await expect(advertisements.getByRole("button", { name: "Resume ad rotation" })).toBeVisible();
  await page.clock.runFor(8000);
  await expect(advertisements.getByRole("button", { name: "Show Water can delivery" })).toHaveAttribute("aria-current", "true");
  await advertisements.getByRole("button", { name: "Show Bills" }).press("Enter");
  await expect(advertisements.getByRole("link", { name: "Bills" })).toHaveAttribute("href", "/app/offerings/bills?zone_id=greenwood");
  await expect(page.getByRole("navigation", { name: "Customer workspace" }).getByRole("link", { name: "Activity" })).toBeVisible();
});

test("Zonapp Kit tiles require a label and icon and keep the full link touchable", async ({ page }) => {
  const assets = new URL("../../../../mini-apps/kit/go/workspace-header/", import.meta.url);
  await page.route("**/kit-tile-test/header.js", route => route.fulfill({
    contentType: "text/javascript", body: readFileSync(new URL("header.js", assets), "utf8")
  }));
  await page.route("**/kit-tile-test/header.css", route => route.fulfill({
    contentType: "text/css", body: readFileSync(new URL("header.css", assets), "utf8")
  }));
  await page.route("**/kit-tile-test/", route => route.fulfill({ contentType: "text/html", body: `
    <!doctype html><html lang="en"><head><title>Kit tile</title>
    <meta name="viewport" content="width=device-width,initial-scale=1">
    <link rel="stylesheet" href="header.css"></head><body>
    <main><h1>Services</h1><ul class="zon-workspace-tiles"><li></li></ul></main>
    <script type="module">
      import {createWorkspaceTile} from './header.js';
      const icon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
      const tile = createWorkspaceTile({href: '#notes', label: 'My note', icon});
      for (const input of [{href: '#notes', label: '', icon}, {href: '#notes', label: 'My note'}]) {
        try {
          createWorkspaceTile(input);
          throw new Error('Invalid tile was accepted');
        } catch (error) {
          if (!(error instanceof TypeError)) throw error;
        }
      }
      document.querySelector('li').append(tile);
    </script></body></html>` }));
  await page.setViewportSize({ width: 320, height: 760 });
  await page.goto("/kit-tile-test/");
  const tile = page.getByRole("link", { name: "My note", exact: true });
  await expect(tile).toBeVisible();
  const box = (await tile.boundingBox())!;
  expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44);
  await page.keyboard.press("Tab");
  await expect(tile).toBeFocused();
  await expect(tile).toHaveCSS("outline-style", "solid");
  await noOverflow(page);
});
