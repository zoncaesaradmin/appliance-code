import type { Page } from "@playwright/test";
import { accessibility, business, capture, expect, expectIconControl, locality, noOverflow, test } from "./fixtures";

const phone = { width: 360, height: 800 };
const narrow = { width: 320, height: 800 };
const desktop = { width: 1440, height: 900 };

async function inspectLayouts(page: Page, name: string) {
  await noOverflow(page);
  await accessibility(page);
  await capture(page, `${name}-360`);
  await page.setViewportSize(narrow);
  await noOverflow(page);
  await page.setViewportSize(desktop);
  await noOverflow(page);
  await capture(page, `${name}-1440`);
  await page.setViewportSize(phone);
}

test("Activity recovers a receipt read and preserves failed feedback", async ({ page, arrange }) => {
  await arrange({ journey: "activity", failRead: true, failUpdate: true, failRefresh: true });
  await page.setViewportSize(phone);
  await page.goto("/app/activity");
  await expect(page.getByRole("heading", { name: "Activity", exact: true })).toBeVisible();
  await expect(page.getByRole("alert")).toContainText("Could not load activity");
  await page.getByRole("button", { name: "Retry activity" }).click();
  const order = page.locator("summary").filter({ hasText: "Laundry pickup" });
  await expect(order).toContainText("Completed");
  await inspectLayouts(page, "activity");
  await order.press("Enter");
  await expect(page.getByText(business, { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Give feedback" }).click();
  const feedback = page.getByRole("textbox", { name: "Feedback (optional)" });
  const rating = page.getByRole("combobox", { name: "Rating (optional)" });
  const notServed = page.getByRole("checkbox", { name: "Order not served" });
  await page.setViewportSize(narrow);
  await expect(rating).toHaveCSS("height", "44px");
  await expect(rating).toHaveCSS("padding-inline-start", "12px");
  await rating.selectOption("4");
  await expect(notServed).toHaveCSS("inline-size", "20px");
  const choice = page.locator("label").filter({ has: notServed });
  await expect(choice).toHaveCSS("min-block-size", "44px");
  await choice.getByText("Order not served").click();
  await expect(notServed).toBeChecked();
  await notServed.press("Space");
  await expect(notServed).not.toBeChecked();
  await noOverflow(page);
  await page.getByRole("button", { name: "Cancel" }).scrollIntoViewIfNeeded();
  await capture(page, "customer-feedback-controls-320");
  await page.setViewportSize(desktop);
  await capture(page, "customer-feedback-controls-1440");
  await page.setViewportSize(phone);
  await feedback.fill("Pickup was straightforward.");
  const send = page.getByRole("button", { name: "Send feedback" });
  await send.click();
  await expect(page.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(feedback).toHaveValue("Pickup was straightforward.");
  await expect(rating).toHaveValue("4");
  await capture(page, "activity-feedback-retry-360");
  await send.click();
  await expect(page.getByRole("status").filter({ hasText: "Feedback saved." })).toHaveClass(/sr-only/);
  const submitted = page.getByText("Feedback submitted", { exact: true });
  await expect(submitted).toBeFocused();
  await expect(page.getByText("Pickup was straightforward.", { exact: true })).toBeVisible();
  await expect(page.getByText(/Could not refresh activity/)).toBeVisible();
  await expect(page.getByRole("button", { name: /give feedback|edit feedback/i })).toHaveCount(0);
  await page.getByRole("button", { name: "Retry activity" }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(feedback).toHaveCount(0);
  await page.reload();
  await order.press("Enter");
  await expect(submitted).toBeVisible();
  await expect(page.getByText("4 / 5", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /give feedback|edit feedback/i })).toHaveCount(0);
});

test("feedback submitted from another tab stays read-only", async ({ page, arrange }) => {
  await arrange({ journey: "activity", feedbackAlreadySubmitted: true });
  await page.setViewportSize(narrow);
  await page.goto("/app/activity");
  await page.locator("summary").filter({ hasText: "Laundry pickup" }).press("Enter");
  await page.getByRole("button", { name: "Give feedback" }).click();
  await page.getByRole("textbox", { name: "Feedback (optional)" }).fill("Unsaved feedback from this tab.");
  await page.getByRole("button", { name: "Send feedback" }).click();
  await expect(page.getByText("Feedback submitted", { exact: true })).toBeFocused();
  await expect(page.getByText("Feedback already submitted.", { exact: true })).toHaveRole("status");
  await expect(page.getByText("Feedback from the other tab.", { exact: true })).toBeVisible();
  await expect(page.getByText("Unsaved feedback from this tab.", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /give feedback|edit feedback/i })).toHaveCount(0);
});

test("a customer sees a Water Can delivery change and can cancel the affected order", async ({ page, arrange }) => {
  await arrange({ journey: "activity" });
  const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
  let cancelled = false;
  let noticeReads = 0;
  await page.route(url => url.pathname === "/api/offering/v1/purchases", route => {
    if (new URL(route.request().url()).searchParams.get("delivery_updates") === "true") noticeReads++;
    return route.fulfill({ json: { orders: [{
      id, purchase_id: id, provider_id: "test-provider", provider_name: "Greenwood Waters",
      geo_zone_id: "greenwood", offering_slug: "water-can", offering_name: "Water Can",
      status: cancelled ? "cancelled" : "accepted", fulfillment_details: "", total_minor: 4000, currency: "INR",
      created_at: "2027-01-03T10:00:00Z", lines: [],
      water_delivery: { start: "2027-01-04T11:30:00Z", end: "2027-01-04T13:30:00Z" },
      delivery_change: {
        previous: { start: "2027-01-04T01:30:00Z", end: "2027-01-04T03:30:00Z" },
        changed_at: "2027-01-03T12:00:00Z"
      }
    }] } });
  });
  await page.route("**/api/offering/v1/orders/" + id, route => {
    expect(route.request().method()).toBe("PATCH");
    expect(route.request().postDataJSON()).toEqual({ status: "cancelled" });
    cancelled = true;
    return route.fulfill({ status: 204 });
  });
  await page.setViewportSize(narrow);
  await page.goto("/app/notifications");
  await expect(page.getByRole("heading", { name: "Notifications" })).toBeVisible();
  const order = page.locator("summary").filter({ hasText: "Water Can" });
  await expect(order).toContainText("Delivery changed");
  await expect(order).toContainText(/5:00\s*pm/i);
  await order.press("Enter");
  await expect(page.getByText(/Previous delivery/)).toContainText(/7:00\s*am/i);
  const cancelButton = page.getByRole("button", { name: "Cancel order" });
  await expect(cancelButton).toBeEnabled();
  await noOverflow(page);
  await capture(page, "water-delivery-changed-320");
  await page.setViewportSize(desktop);
  await capture(page, "water-delivery-changed-1440");
  await cancelButton.click();
  const dialog = page.getByRole("dialog", { name: "Cancel this order?" });
  await dialog.getByRole("button", { name: "Keep order" }).click();
  expect(cancelled).toBe(false);
  await cancelButton.click();
  await dialog.getByRole("button", { name: "Cancel order" }).click();
  await expect(order).toContainText("Cancelled");
  await expect(dialog).toBeHidden();
  expect(noticeReads).toBeGreaterThan(0);
  await page.goto("/app/activity");
  await expect(order).toContainText("Cancelled");
});

test("checkout requires a fresh confirmation after a quote change and opens Activity after confirmation", async ({ page, arrange }) => {
  await arrange({ journey: "checkout", failRead: true, failUpdate: true });
  const submissions: { key: string; instructions: string }[] = [];
  page.on("request", request => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/offering/v1/purchases") {
      submissions.push({ key: request.headers()["idempotency-key"], instructions: request.postDataJSON().fulfillment_details });
    }
  });
  await page.setViewportSize(phone);
  await page.goto("/app/cart");
  await expect(page.getByRole("heading", { name: "Cart", exact: true })).toBeVisible();
  await expect(page.getByText(locality, { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Retry cart" }).click();
  await page.getByRole("button", { name: "Add one Wash and fold" }).click();
  await expect(page.getByText(/₹158/)).toBeVisible();
  const confirm = page.getByRole("button", { name: "Confirm order" });
  await expect(confirm).toBeEnabled();
  await expect(page.getByRole("textbox")).toHaveCount(0);
  await inspectLayouts(page, "checkout-confirm");
  if (process.env.UI_COMPARE) await expect(page).toHaveScreenshot("checkout-confirm-360.png");
  await confirm.click();
  await expect(page.getByRole("alert")).toContainText("Check the updated total before confirming");
  await expect(page.getByRole("alert")).toBeFocused();
  await expect(page.getByText(/₹178/)).toBeVisible();
  await expect(confirm).toBeEnabled();
  await expect(page.getByText("Order placed.")).toHaveCount(0);
  expect(submissions).toHaveLength(1);
  await capture(page, "checkout-changed-quote-360");
  await confirm.click();
  await expect(page.getByText("Order placed.")).toBeVisible();
  expect(submissions.map(entry => entry.instructions)).toEqual(["", ""]);
  expect(new Set(submissions.map(entry => entry.key)).size).toBe(2);
  await page.getByRole("link", { name: "View activity" }).click();
  await expect(page).toHaveURL(/\/app\/activity$/);
  await expect(page.locator("summary").filter({ hasText: "Laundry pickup" })).toContainText("Submitted");
});

test("Water Can cart can return to the supplier or remove its last item", async ({ page, arrange }) => {
  await arrange({ journey: "checkout", waterCanCart: true });
  const id = "6b048e3a815540f490ec152bb7af07c9";
  const waterCan = `/app/mini-apps/water-can/?zone_id=greenwood&checkout_id=${id}&supplier_id=water-supply`;
  const cart = `/app/cart?zone_id=greenwood&source=water-can&checkout_id=${id}&supplier_id=water-supply`;
  await page.route(url => url.pathname === "/app/mini-apps/water-can/", route => route.fulfill({
    contentType: "text/html", body: `<!doctype html><title>Water Can</title><h1>Water Can supplier</h1><a href="${cart.replaceAll("&", "&amp;")}">View cart</a>`
  }));
  await page.setViewportSize(narrow);
  await page.goto(waterCan);
  await page.getByRole("link", { name: "View cart" }).click();
  const cartHeading = page.getByRole("heading", { name: "Cart", exact: true });
  const supplierBack = page.getByRole("main").getByRole("link", { name: "Back to Water Can" });
  const confirm = page.getByRole("button", { name: "Confirm order" });
  await expect(confirm).toBeEnabled();
  await expect(supplierBack).toHaveAttribute("href", waterCan);
  await expectIconControl(supplierBack, "Back to Water Can");
  for (const viewport of [narrow, desktop]) {
    await page.setViewportSize(viewport);
    const back = (await supplierBack.boundingBox())!;
    expect(back.y + back.height).toBeLessThan((await cartHeading.boundingBox())!.y);
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `water-can-cart-${viewport.width}`);
  }

  await page.goBack();
  await expect(page).toHaveURL(url => url.pathname + url.search === waterCan);
  await page.goForward();
  await supplierBack.click();
  await expect(page).toHaveURL(url => url.pathname + url.search === waterCan);
  await page.getByRole("link", { name: "View cart" }).click();
  await page.getByRole("button", { name: "Remove one Drinking water can" }).click();
  await expect(page.getByText("Your cart is empty.")).toBeVisible();
  await expect(confirm).toHaveCount(0);
  await expect(page.getByText("Order placed.")).toHaveCount(0);
  await expect(supplierBack).toBeEnabled();
});

test("checkout retries the same order after an unavailable response", async ({ page, arrange }) => {
  await arrange({ journey: "checkout", failUpdate: true, retryCheckout: true });
  const keys: string[] = [];
  page.on("request", request => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/offering/v1/purchases")
      keys.push(request.headers()["idempotency-key"]);
  });
  await page.setViewportSize(phone);
  await page.goto("/app/cart");
  const confirm = page.getByRole("button", { name: "Confirm order" });
  await confirm.click();
  await expect(page.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(page.getByText("Order placed.")).toHaveCount(0);
  await expect(confirm).toBeEnabled();
  expect(keys).toHaveLength(1);
  await confirm.click();
  await expect(page.getByText("Order placed.")).toBeVisible();
  expect(keys).toEqual([keys[0], keys[0]]);
});

test("Menus retries reads and keeps a new item draft after a failed save", async ({ page, arrange }) => {
  await arrange({ journey: "menus", failRead: true, failUpdate: true, failRefresh: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/menus");
  await expect(page.getByRole("heading", { name: "Menus", level: 1, exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: `${business} account` })).toBeVisible();
  await expect(page.getByRole("main").getByText(business, { exact: true })).toHaveCount(0);
  await expect(page.getByRole("main").getByText("Business", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Zonities we serve" })).toHaveAttribute("href", "/provider/zonities");
  await page.getByRole("button", { name: "Retry menu" }).click();
  await page.getByRole("button", { name: /^Wash and fold ₹/ }).click();
  await expect(page.getByRole("list", { name: "Wash and fold variants" })).toBeVisible();
  await inspectLayouts(page, "provider-menus");
  if (process.env.UI_COMPARE) await expect(page).toHaveScreenshot("provider-menus-360.png");
  await page.getByRole("button", { name: "Add item to Laundry pickup" }).click();
  const name = page.getByRole("textbox", { name: "Item name" });
  await expect(name).toBeFocused();
  await page.getByRole("button", { name: "Add Another Variant", exact: true }).click();
  const removeVariant = page.getByRole("button", { name: "Remove variant 2", exact: true });
  await expect(removeVariant).toHaveText("Remove variant");
  for (const viewport of [narrow, desktop]) {
    await page.setViewportSize(viewport);
    await removeVariant.evaluate(button => button.scrollIntoView({ block: "center" }));
    await expect(removeVariant).toBeInViewport();
    await noOverflow(page);
    await capture(page, `provider-remove-variant-${viewport.width}`);
  }
  await removeVariant.click();
  await expect(page.getByRole("textbox", { name: "Variant name" })).toHaveCount(1);
  await page.setViewportSize(phone);
  await name.fill("Wash and fold for large household loads");
  await page.getByRole("textbox", { name: "Variant name" }).fill("5 kg");
  const price = page.getByRole("textbox", { name: "Price", exact: true });
  await price.fill("349");
  const save = page.getByRole("button", { name: "Save item" });
  await save.click();
  await expect(page.locator("form").getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(page.getByText(/Could not refresh menu/)).toBeVisible();
  await expect(price).toHaveValue("349");
  await expect(save).toBeDisabled();
  await expect(page.getByRole("button", { name: "Cancel" })).toBeEnabled();
  await capture(page, "provider-menu-save-retry-360");
  await page.getByRole("button", { name: "Retry menu" }).click();
  await expect(price).toHaveValue("349");
  await save.click();
  await expect(page.getByText("Menu saved.")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Wash and fold for large household loads.*349/ })).toBeVisible();
  await page.setViewportSize(narrow);
  await noOverflow(page);
});

test("coverage keeps the open locality and confirmed switch state through retry", async ({ page, arrange }) => {
  await arrange({ journey: "coverage", failRead: true, failUpdate: true, failRefresh: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/zonities");
  await expect(page.getByRole("heading", { name: "Zonities we serve" })).toBeVisible();
  await expect(page.getByText(/Serving radius · 10 km/)).toBeVisible();
  await page.getByRole("button", { name: "Retry zonity coverage" }).click();
  await expect(page.getByText("West Garden Apartments")).toBeVisible();
  await expect(page.getByText("Outside serving radius")).toHaveCount(0);
  const row = page.getByRole("list", { name: "Zonities", exact: true }).getByRole("listitem").filter({ hasText: locality });
  await row.locator("summary").press("Enter");
  const toggle = row.getByRole("switch", { name: /Laundry pickup/ });
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await expect(toggle).toHaveCSS("min-block-size", "44px");
  await expect(toggle.locator(".workspace-switch__track")).toHaveCSS("inline-size", "48px");
  await inspectLayouts(page, "provider-coverage");
  await toggle.press("Space");
  await expect(row.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await capture(page, "provider-coverage-retry-360");
  await toggle.click();
  await expect(row.getByRole("status").filter({ hasText: "Coverage saved." })).toContainText("Coverage saved.");
  await expect(row.getByRole("status").filter({ hasText: "Coverage saved." })).toHaveClass(/\bsr-only\b/);
  await expect(page.getByText(/Could not refresh zonity coverage/)).toBeVisible();
  await expect(row.getByRole("alert")).toHaveCount(0);
  await expect(row.locator("details")).toHaveAttribute("open", "");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(toggle).toBeDisabled();
  await capture(page, "provider-coverage-refresh-retry-360");
  await page.getByRole("button", { name: "Retry zonity coverage" }).click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(row.locator("summary")).toContainText("1 enabled");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await expect(row.locator("summary")).toContainText("0 enabled");
  await expect(row.getByRole("status").filter({ hasText: "Coverage saved." })).toHaveClass(/\bsr-only\b/);
});

test("coverage Back preserves location settings edits and returns to Menus", async ({ page, arrange }) => {
  await arrange({ journey: "coverage" });
  await page.route(url => url.pathname === "/api/provider/v1/offering/menu-items", route => route.fulfill({
    json: { items: [] }
  }));
  await page.setViewportSize(narrow);
  await page.goto("/provider/menus");
  const coverage = page.getByRole("link", { name: "Zonities we serve" });
  await expect(page.getByRole("link", { name: "Back to menus" })).toHaveCount(0);
  await coverage.click();
  const settings = page.getByRole("link", { name: "Location settings" });
  await settings.click();
  const radius = page.getByRole("spinbutton", { name: "Serving area radius (km)" });
  const businessTimeZone = page.getByRole("combobox", { name: "Business time zone" });
  await radius.fill("24");
  await businessTimeZone.fill("Europe/London");
  const back = page.getByRole("link", { name: "Back to zonities we serve" });
  await back.focus();
  await noOverflow(page);
  await capture(page, "provider-settings-draft-320");
  await back.press("Enter");
  await expect(page.getByText("Serving radius · 10 km")).toBeVisible();
  await settings.click();
  await expect(radius).toHaveValue("24");
  await expect(businessTimeZone).toHaveValue("Europe/London");
  await page.setViewportSize(desktop);
  await capture(page, "provider-settings-draft-1440");
  await page.getByRole("button", { name: "Choose on map" }).click();
  await expect(back).toHaveCount(0);
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(radius).toHaveValue("24");
  await back.click();
  await page.getByRole("link", { name: "Back to menus" }).click();
  await expect(page).toHaveURL(/\/provider\/menus$/);
  await expect(coverage).toBeVisible();
});

test("Menus blocks a stale edit after reconciling an item conflict", async ({ page, arrange }) => {
  await arrange({ journey: "menus", failUpdate: true, menuConflict: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/menus");
  const edit = async (name: string) => {
    await page.getByRole("button", { name: `Actions for ${name}` }).click();
    await page.getByRole("menuitem", { name: "Edit", exact: true }).click();
  };
  await edit("Wash and fold");
  const name = page.getByRole("textbox", { name: "Item name" });
  await name.fill("Wash and fold draft");
  const save = page.getByRole("button", { name: "Save item" });
  await save.click();
  await expect(page.getByRole("alert")).toContainText("This item changed. Reopen it before saving again.");
  await expect(page.getByRole("button", { name: /^Wash and fold updated ₹/ })).toBeVisible();
  await expect(name).toHaveValue("Wash and fold draft");
  await expect(save).toBeDisabled();
  await page.getByRole("button", { name: "Cancel" }).click();
  await edit("Wash and fold updated");
  await expect(name).toHaveValue("Wash and fold updated");
  await expect(save).toBeEnabled();
});

test("Water Can providers plan time slots and turn one dated window off or on from the day view", async ({ page, arrange }) => {
  await arrange({ journey: "coverage", businessTimeZone: "Europe/London" });
  const water = { slug: "water-can", name: "Water Can", menu_enabled: true, enabled: true, participation: { status: "approved", enabled: true } };
  await page.route(url => url.pathname === "/api/provider/v1/offering/operator-offerings", route => route.fulfill({ json: { offerings: [water] } }));
  const zone = { id: "greenwood", name: locality, distance_km: 2.4 };
  await page.route(url => url.pathname === "/api/provider/v1/offering/menu-zonities", route => route.fulfill({ json: { total: 1, zonities: [zone] } }));
  let coverageEnabled = false;
  await page.route(url => url.pathname === "/api/provider/v1/offering/zonity-coverage", route => {
    if (route.request().method() === "PUT") {
      const input = route.request().postDataJSON();
      expect(input).toMatchObject({ zonity_id: zone.id, offering_slug: water.slug });
      coverageEnabled = input.enabled;
      return route.fulfill({ status: 204 });
    }
    const enabled = coverageEnabled ? [{ zonity_id: zone.id, offering_slug: water.slug }] : [];
    return route.fulfill({ json: { enabled, outside_range: [] } });
  });
  const existingExceptions = [{ date: "2027-01-11", windows: [] }];
  let schedule = {
    version: 1, time_zone: "Europe/London", exceptions: existingExceptions,
    weekly: [
      { start: "07:00", end: "09:00", days: [1, 3], enabled: true },
      { start: "10:00", end: "11:00", days: [1], enabled: false },
    ]
  };
  await page.route(url => url.pathname === "/api/provider/v1/offering/water-schedule", route => {
    expect(new URL(route.request().url()).searchParams.get("zonity_id")).toBe(zone.id);
    if (route.request().method() === "PUT") {
      const input = route.request().postDataJSON();
      expect(input.version).toBe(schedule.version);
      expect(input.time_zone).toBe("Europe/London");
      expect(input).not.toHaveProperty("enabled");
      schedule = { ...input, version: input.version + 1 };
    }
    return route.fulfill({ json: schedule });
  });
  const runs = [
    { zonity: zone, start: "2027-01-04T01:30:00Z", end: "2027-01-04T03:30:00Z", scheduled: true, skipped: false,
      can_change: true, orders: 1, open_orders: 1, cans: 3 },
    { zonity: zone, start: "2027-01-04T07:30:00Z", end: "2027-01-04T09:30:00Z", scheduled: true, skipped: false,
      can_change: true, orders: 0, open_orders: 0, cans: 0 },
    { zonity: { id: "river", name: "River Court", distance_km: 1.3 }, start: "2027-01-04T11:30:00Z", end: "2027-01-04T13:30:00Z",
      scheduled: false, skipped: false, can_change: false, orders: 2, open_orders: 1, cans: 6 },
  ];
  let changes = 0;
  await page.route(url => url.pathname === "/api/provider/v1/offering/water-delivery-day", route => {
    const date = new URL(route.request().url()).searchParams.get("date");
    if (route.request().method() === "PATCH") {
      expect(date).toBe("2027-01-04");
      expect(route.request().postDataJSON()).toEqual({
        zonity_id: zone.id, start: runs[0].start, end: runs[0].end, enabled: changes === 2
      });
      if (++changes === 1) return route.fulfill({ status: 409, json: { title: "This window changed." } });
      runs[0].skipped = changes === 2;
      runs[0].scheduled = !runs[0].skipped;
      if (runs[0].skipped) {
        Object.assign(runs[0], { orders: 0, open_orders: 0, cans: 0 });
        Object.assign(runs[1], { orders: 1, open_orders: 1, cans: 3 });
      }
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ json: { date, runs: date === "2027-01-04" ? runs : [] } });
  });
  await page.route(url => url.pathname === "/api/provider/v1/offering/work", route => {
    const query = new URL(route.request().url()).searchParams;
    if (query.has("run_zone")) {
      expect(query.get("run_zone")).toBe("river");
      expect(query.get("run_start")).toBe(runs[2].start);
      expect(query.get("run_end")).toBe(runs[2].end);
    }
    return route.fulfill({ json: { orders: [] } });
  });
  await page.setViewportSize(narrow);
  await page.goto("/provider/zonities");
  await page.getByText(locality, { exact: true }).click();
  const coverageSwitch = page.getByRole("switch", { name: `Water Can in ${locality}` });
  const opener = page.getByRole("button", { name: `Delivery schedule for ${locality}` });
  await expect(coverageSwitch).toHaveAttribute("aria-checked", "false");
  await expect(opener).toBeDisabled();
  await noOverflow(page);
  await capture(page, "water-coverage-disabled-320");
  await coverageSwitch.press("Space");
  await expect(coverageSwitch).toHaveAttribute("aria-checked", "true");
  await expect(opener).toBeEnabled();
  await capture(page, "water-coverage-enabled-320");
  await page.setViewportSize(desktop);
  await noOverflow(page);
  await capture(page, "water-coverage-enabled-1440");
  await page.setViewportSize(narrow);
  await coverageSwitch.focus();
  await page.keyboard.press("Tab");
  await expect(opener).toBeFocused();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Weekly delivery schedule" });
  await expect(dialog.getByRole("checkbox", { name: "Take scheduled orders" })).toHaveCount(0);
  await expect(dialog.getByRole("checkbox", { name: "Enabled", exact: true })).toHaveCount(0);
  await expect(dialog.getByRole("group", { name: "Time slot 1", exact: true })).toBeVisible();
  await expect(dialog.getByRole("group", { name: "Time slot 2 · Inactive" }).getByLabel("Start time")).toBeDisabled();
  await expect(dialog.getByText("Orders close 1 hour before each window.", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "Add another time slot", exact: true }).click();
  const evening = dialog.getByRole("group", { name: "Time slot 3" });
  await evening.getByLabel("Start time").fill("17:00");
  await evening.getByLabel("End time").fill("19:00");
  await evening.getByRole("checkbox", { name: "Wed" }).check();
  await expect(dialog.getByRole("button", { name: "Add date exception" })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Save schedule" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Delivery schedule saved." })).toHaveText("Delivery schedule saved.");
  await expect(dialog).toHaveCount(0);
  await expect(opener).toBeFocused();
  await opener.click();
  await expect(dialog.getByRole("group", { name: "Time slot 3" }).getByLabel("Start time")).toHaveValue("17:00");
  expect(schedule.weekly.map(window => [window.start, window.enabled])).toEqual([["07:00", true], ["10:00", false], ["17:00", true]]);
  expect(schedule.exceptions).toEqual(existingExceptions);
  await noOverflow(page);
  await capture(page, "water-schedule-editor-320");
  await page.setViewportSize(desktop);
  await noOverflow(page);
  await capture(page, "water-schedule-editor-1440");
  await page.setViewportSize(narrow);
  await page.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await expect(coverageSwitch).toHaveAttribute("aria-checked", "true");
  await coverageSwitch.click();
  await expect(coverageSwitch).toHaveAttribute("aria-checked", "false");
  await expect(opener).toBeDisabled();
  await coverageSwitch.click();
  await expect(coverageSwitch).toHaveAttribute("aria-checked", "true");

  await page.goto("/provider/work");
  await page.getByRole("button", { name: "Delivery schedule", exact: true }).click();
  await page.getByLabel("Delivery date").fill("2027-01-04");
  const rows = page.getByRole("list", { name: "Delivery windows in time order" }).getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.first()).toContainText("2.4 km");
  await expect(rows.first().locator("time")).toContainText(/1:30.*3:30/);
  const turnOff = rows.first().getByRole("button", { name: /Turn off window/ });
  const turnOn = rows.first().getByRole("button", { name: /Turn on window/ });
  await turnOff.press("Enter");
  await expect(rows.first().getByRole("alert")).toBeVisible();
  await expect(turnOff).toBeEnabled();
  await turnOff.click();
  await expect(turnOn).toBeVisible();
  await expect(rows.first()).toContainText("Off for this date");
  await expect(rows.first()).toContainText("0 orders · 0 cans");
  await expect(rows.nth(1)).toContainText("1 order · 3 cans");
  await expect(rows.nth(1).getByRole("button", { name: /View orders/ })).toBeVisible();
  await expect(rows.last()).toContainText("River Court");
  await expect(rows.last()).toContainText("2 orders · 6 cans");
  await noOverflow(page);
  await capture(page, "water-delivery-day-320");
  await page.setViewportSize(desktop);
  await capture(page, "water-delivery-day-1440");
  await turnOn.press("Enter");
  await expect(turnOff).toBeVisible();
  await expect(rows.first()).not.toContainText("Off for this date");
  expect(changes).toBe(3);
  await rows.last().getByRole("button", { name: /View orders/ }).press("Enter");
  await expect(page.getByText(/River Court · Mon/)).toBeFocused();
});

test.describe("Water Can checkout in the customer time zone", () => {
  test.use({ timezoneId: "America/New_York" });

  test("the customer menu shows three read-only Calendar tiles", async ({ page, arrange }) => {
    await arrange({});
    const windows = [
      { start: "2027-01-04T15:00:00Z", end: "2027-01-04T17:00:00Z" },
      { start: "2027-01-05T15:00:00Z", end: "2027-01-05T17:00:00Z" },
      { start: "2027-01-06T15:00:00Z", end: "2027-01-06T17:00:00Z" }
    ];
    await page.route(url => url.pathname === "/api/offering/v1/menus", route => route.fulfill({
      json: {
        menus: [{ provider_id: "water-supply", provider_name: "Southside Water Supply",
          offering_slug: "water-can", name: "Water Can", water_delivery: { state: "available", windows } }],
        items: [{ id: "refill", product_id: "refill", provider_id: "water-supply", offering_slug: "water-can",
          name: "Drinking water can", variant: "25 Litre", price_minor: 4600, currency: "INR" }]
      }
    }));
    await page.goto("/app/offerings/water-can");
    const delivery = page.getByRole("region", { name: "Delivery slots" });
    const tiles = delivery.getByRole("listitem");
    await expect(tiles).toHaveCount(3);
    await expect(tiles.first()).toHaveClass(/delivery-slot--next/);
    await expect(tiles.first()).toContainText(/Order by 9:00 am/i);
    await expect(tiles.last().locator("time")).toHaveAttribute("datetime", windows[2].start);
    await expect(delivery.locator("a, button, [tabindex]")).toHaveCount(0);
    for (const viewport of [narrow, desktop]) {
      await page.setViewportSize(viewport);
      await noOverflow(page);
      await accessibility(page);
      await capture(page, `delivery-calendar-menu-${viewport.width}`);
    }
  });

  test("Water Can checkout shows a changed delivery window and requires confirmation again", async ({ page, arrange }) => {
    await arrange({ waterCanCart: true });
    const window = { start: "2027-01-04T01:30:00Z", end: "2027-01-04T03:30:00Z" };
    const later = { start: "2027-01-04T11:30:00Z", end: "2027-01-04T13:30:00Z" };
    let attempts = 0;
    await page.route(url => url.pathname === "/api/offering/v1/cart", async route => {
      const item = { id: "refill", product_id: "refill", name: "Drinking water can", variant: "20 L", price_minor: 4000,
        offering_slug: "water-can", provider_id: "water-supply", published: true, currency: "INR", quantity: 2, available: true };
      return route.fulfill({ json: attempts >= 2 ? { version: 2, lines: [], groups: [] } : {
        version: 1, lines: [item], groups: [{ provider_id: item.provider_id, provider_name: "Southside Water Supply",
          available: true, currency: "INR", total_minor: 8000, quote: attempts ? "evening" : "morning",
          water_delivery: { state: "available", windows: attempts ? [later] : [window, later] }
        }]
      } });
    });
    await page.route(url => url.pathname === "/api/offering/v1/purchases", route => {
      expect(route.request().postDataJSON().quote).toBe(attempts ? "evening" : "morning");
      attempts++;
      return route.fulfill(attempts === 1 ? { status: 409, json: { detail: "The quote changed." } }
        : { status: 201, json: { id: "scheduled-order" } });
    });
    await page.goto("/app/settings");
    const timeZone = page.getByRole("combobox", { name: "Time zone" });
    await expect(timeZone).toHaveAttribute("placeholder", "America/New_York");
    await timeZone.fill("UTC");
    await page.getByRole("button", { name: "Save settings" }).click();
    await expect(page.getByText("Settings saved on this device.")).toBeVisible();
    await page.goto("/app/cart");
    const delivery = page.getByRole("region", { name: "Delivery slot", exact: true });
    const slot = delivery.getByRole("listitem");
    await expect(slot).toHaveCount(1);
    await expect(slot.locator("time .sr-only")).toHaveText(/Mon.*Jan.*4|Mon.*4.*Jan/);
    await expect(slot.getByText(/1:30.*3:30/)).toBeVisible();
    await page.goto("/app/settings");
    await timeZone.clear();
    await page.getByRole("button", { name: "Save settings" }).click();
    await page.goto("/app/cart");
    await expect(slot.locator("time .sr-only")).toHaveText(/Sun.*Jan.*3|Sun.*3.*Jan/);
    await expect(slot.getByText(/8:30.*10:30/)).toBeVisible();
    await page.setViewportSize(narrow);
    await noOverflow(page);
    await capture(page, "delivery-calendar-checkout-320");
    const confirm = page.getByRole("button", { name: "Confirm order" });
    await confirm.click();
    await expect(page.getByRole("alert")).toContainText("Your delivery window changed");
    await expect(slot.locator("time")).toHaveAttribute("datetime", later.start);
    await expect(confirm).toBeEnabled();
    expect(attempts).toBe(1);
    await confirm.click();
    await expect(page.getByText(/Order placed for Mon/)).toBeVisible();
    expect(attempts).toBe(2);
  });
});
