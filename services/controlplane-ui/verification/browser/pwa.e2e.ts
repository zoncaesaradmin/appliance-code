import type { Locator, Page } from "@playwright/test";
import { accessibility, business, capture, expect, locality, longLocality, noOverflow, test } from "./fixtures";

const phone = { width: 360, height: 800 };
const wide = { width: 1440, height: 900 };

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
    await expect(page.getByRole("heading", { name: "Services near you" })).toBeVisible();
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

test("customer recovers the directory in the same locality", async ({ page, arrange }) => {
  await arrange({ failRead: true });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  const failure = page.getByRole("alert").filter({ hasText: "Could not load offerings" });
  await expect(failure).toBeVisible();
  await expect(page.getByText("No offerings are available", { exact: false })).toHaveCount(0);
  await accessibility(page);
  await capture(page, "customer-360-retry");
  await failure.getByRole("button", { name: "Retry offerings" }).press("Enter");
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await expect(page.getByText(locality, { exact: true })).toBeVisible();
  await expect(failure).toHaveCount(0);
});

test("customer selects an eligible locality and sees only its services and active orders", async ({ page, arrange }) => {
  await arrange({ multipleZones: true, activeOrder: true });
  await page.setViewportSize(phone);
  await page.goto("/app/offerings");
  const laundry = page.getByRole("link", { name: "Laundry pickup" });
  await expect(page.getByText("Choose a zonity to see its offerings.")).toBeVisible();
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

test("customer sees distinct empty and offline states and reconnects", async ({ page, context, arrange }) => {
  await arrange({ empty: true });
  await page.goto("/app/offerings");
  const empty = page.getByText("No offerings are available in this zonity right now.");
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
  await expect(page.getByRole("heading", { name: "Work" })).toBeVisible();
  await expect(page.locator("main").getByText(business, { exact: true })).toBeVisible();
  await expect(entry).toContainText("Submitted");
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "provider-360-queue");
  if (process.env.UI_COMPARE) await expect(page).toHaveScreenshot("provider-360.png");
  const offeringFilter = page.getByRole("combobox", { name: "Offering", exact: true });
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
  await expect(page.getByText("Status updated.")).toBeVisible();
  await expect(entry).toContainText("Accepted");
  await expect(offeringFilter).toHaveValue("laundry");
  await expect(page.getByRole("button", { name: "Mark completed" })).toBeVisible();
  await page.setViewportSize(wide);
  await noOverflow(page);
  await capture(page, "provider-1440-accepted");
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

test("showcase renders real primitives with dialog focus recovery and retry", async ({ page, arrange }) => {
  await arrange();
  await page.setViewportSize(phone);
  await page.goto("/ui-showcase/");
  const opener = page.getByRole("button", { name: "Open dialog" });
  await page.screenshot({ path: test.info().outputPath("showcase-full.png"), fullPage: true, animations: "disabled" });
  await opener.click();
  await expect(page.getByRole("dialog", { name: "Choose a locality" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "Retry work" }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await noOverflow(page);
  await capture(page, "showcase-360-recovered");
});
