import type { Locator, Page } from "@playwright/test";
import { accessibility, business, capture, expect, expectIconControl, noOverflow, test } from "./fixtures";

const phone = { width: 320, height: 720 };
const desktop = { width: 1440, height: 900 };

async function current(nav: Locator, name: string, state: "page" | "location" = "page") {
  const link = nav.getByRole("link", { name, exact: true });
  await expect(nav.locator("a[aria-current]")).toHaveCount(1);
  await expect(link).toHaveAttribute("aria-current", state);
  await expect(link).toHaveCSS("text-decoration-line", "underline");
  await expect(link).toBeInViewport({ ratio: 1 });
}

async function checkPlacement(page: Page, nav: Locator, bottom: boolean) {
  const banner = (await page.getByRole("banner").boundingBox())!;
  const bar = (await nav.boundingBox())!;
  const main = (await page.getByRole("main").boundingBox())!;
  expect(bar.y).toBeGreaterThanOrEqual(banner.y + banner.height);
  if (bottom) expect(bar.y + bar.height).toBeCloseTo(page.viewportSize()!.height, 0);
  else expect(bar.y + bar.height).toBeLessThanOrEqual(main.y);
}

async function openAccountWithKeyboard(page: Page, trigger: Locator, firstLink: string) {
  await trigger.focus();
  await page.keyboard.press("Enter");
  const menu = page.getByRole("group", { name: "Account options" });
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Tab");
  const first = menu.getByRole("link", { name: firstLink, exact: true });
  await expect(first).toBeFocused();
  await expect(first).toHaveCSS("outline-style", "solid");
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await expect(menu).toHaveCount(0);
  return menu;
}

for (const viewport of [phone, desktop]) {
  const suffix = `${viewport.width}`;

  test(`customer navigation marks service details and account destinations at ${suffix}px`, async ({ page, arrange }) => {
    await arrange({ longName: true });
    await page.setViewportSize(viewport);
    await page.goto("/app/offerings");
    const header = page.getByRole("banner");
    const nav = page.getByRole("navigation", { name: "Customer workspace" });
    const trigger = header.getByRole("button", { name: "Account" });
    await current(nav, "Explore");
    await checkPlacement(page, nav, viewport === phone);
    await page.getByRole("link", { name: "Laundry pickup", exact: true }).click();
    await expect(page).toHaveURL(/\/app\/offerings\/laundry$/);
    await current(nav, "Explore", "location");
    await noOverflow(page);
    await capture(page, `customer-navigation-${suffix}`);

    const menu = await openAccountWithKeyboard(page, trigger, "Profile");
    const membership = header.getByRole("link", { name: "Zonity membership status, active", exact: true });
    await expectIconControl(membership, "Zonity membership status, active");
    await membership.press("Enter");
    await expect(page.getByRole("heading", { name: "My Zonities" })).toBeVisible();
    await expect(membership).toHaveAttribute("aria-current", "page");
    await expect(nav.locator("a[aria-current]")).toHaveCount(0);
    await trigger.click();
    await current(menu, "My Zonities");
    await accessibility(page);
    await capture(page, `customer-account-navigation-${suffix}`);
    await page.getByRole("heading", { name: "My Zonities" }).click();
    await expect(menu).toHaveCount(0);
    await page.goBack();
    await current(nav, "Explore", "location");
    const notifications = header.getByRole("link", { name: "Notifications", exact: true });
    await expectIconControl(notifications, "Notifications");
    await notifications.click();
    await expect(notifications).toHaveAttribute("aria-current", "page");
    await nav.getByRole("link", { name: "Activity" }).click();
    await current(nav, "Activity");
  });

  test(`customer Back and Forward restore the locality at ${suffix}px`, async ({ page, arrange }) => {
    await arrange({ multipleZones: true });
    await page.setViewportSize(viewport);
    let membershipStatus = 200;
    await page.route("**/api/app/v1/onboarding/memberships", route => membershipStatus === 200 ? route.fallback() :
      route.fulfill({ status: membershipStatus, json: { detail: membershipStatus === 401 ? "Sign in first." : "Memberships are unavailable." } }));
    await page.goto("/app/offerings?zone_id=east");
    const nav = page.getByRole("navigation", { name: "Customer workspace" });
    const locality = page.getByRole("link", { name: "East Courtyard, view My Zonities" });
    await expect(locality).toBeVisible();
    await page.getByRole("link", { name: "Home-style meals", exact: true }).click();
    await expect(page.getByRole("main").getByText("East Courtyard", { exact: true })).toBeVisible();
    await page.getByRole("link", { name: "Back to Explore", exact: true }).click();
    await expect(locality).toBeVisible();
    await nav.getByRole("link", { name: "Activity" }).click();
    await nav.getByRole("link", { name: "Dashboard" }).click();
    await page.getByRole("combobox", { name: "Zonity", exact: true }).selectOption({ label: "Greenwood Residency · Resident" });
    await expect(page).toHaveURL(/\/app\?zone_id=greenwood$/);
    await page.goBack();
    await page.goBack();
    await expect(locality).toBeVisible();
    await page.goForward();
    await page.goForward();
    await expect(page.getByRole("combobox", { name: "Zonity", exact: true })).toHaveValue(/greenwood/);
    await page.goBack();
    await page.goBack();

    membershipStatus = 503;
    await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })));
    await expect(page.getByRole("alert")).toContainText("Could not refresh zonity memberships");
    await expect(locality).toBeVisible();
    await expect(page.getByRole("button", { name: "Find a zonity", exact: true })).toHaveCount(0);
    membershipStatus = 200;
    await page.getByRole("button", { name: "Retry zonity memberships" }).click();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await expect(locality).toBeVisible();
    await capture(page, `customer-back-locality-${suffix}`);

    membershipStatus = 401;
    await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })));
    await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
    expect(new URL(page.url()).searchParams.get("next")).toBe("/app/offerings?zone_id=east");
  });

  test(`provider navigation keeps Menus active across scoped tabs at ${suffix}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/dashboard/laundry/menu");
    const nav = page.getByRole("navigation", { name: "Provider workspace" });
    const scoped = page.getByRole("navigation", { name: "Menu management" });
    const trigger = page.getByRole("button", { name: `${business} account` });
    await current(nav, "Menus", "location");
    await current(scoped, "Menu");
    await checkPlacement(page, nav, viewport === phone);
    const dashboardLabel = await nav.getByRole("link", { name: "Dashboard" }).evaluate(link => {
      const text = document.createRange();
      text.selectNode(link.lastChild!);
      return text.getClientRects().length;
    });
    expect(dashboardLabel).toBe(1);
    await scoped.getByRole("link", { name: "Zonities" }).click();
    await current(scoped, "Zonities");
    await current(nav, "Menus", "location");
    await noOverflow(page);
    await capture(page, `provider-navigation-${suffix}`);
    await page.goBack();
    await current(scoped, "Menu");
    await page.goForward();
    await current(scoped, "Zonities");

    const menu = await openAccountWithKeyboard(page, trigger, "Profile");
    await trigger.click();
    await menu.getByRole("link", { name: "Settings" }).click();
    await expect(page.getByRole("heading", { name: "Settings", exact: true })).toBeVisible();
    await trigger.click();
    await current(menu, "Settings");
    await expect(menu.getByRole("button", { name: "Sign out" })).toBeInViewport({ ratio: 1 });
    await accessibility(page);
    await capture(page, `provider-account-navigation-${suffix}`);
    await nav.getByRole("link", { name: "Activity" }).click();
    await expect(menu).toHaveCount(0);
    await current(nav, "Activity");
  });

  test(`provider Back and Forward restore the selected business at ${suffix}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus", multipleBusinesses: true });
    await page.setViewportSize(viewport);
    await page.goto("/provider/menus?provider_id=laundry-shop");
    const picker = page.getByRole("combobox", { name: "Provider", exact: true });
    await expect(picker).toHaveValue("laundry-shop");
    await page.getByRole("navigation", { name: "Provider workspace" }).getByRole("link", { name: "Activity" }).click();
    await picker.selectOption("meal-shop");
    await expect(page).toHaveURL(/\/provider\/work\?provider_id=meal-shop$/);
    await page.goBack();
    await expect(picker).toHaveValue("laundry-shop");
    await page.goForward();
    await expect(picker).toHaveValue("meal-shop");
  });

  test(`operator navigation marks the exact route and keeps wrapped links reachable at ${suffix}px`, async ({ page, arrange }) => {
    await arrange({ journey: "overview", fullOperatorNavigation: true });
    await page.setViewportSize(viewport);
    await page.goto("/operator/providers/requests");
    const header = page.getByRole("banner");
    const nav = page.getByRole("navigation", { name: "Operator workspace" });
    const trigger = header.getByRole("button", { name: "Greenwood Service Network Coordinator account" });
    await current(nav, "Access requests");
    await checkPlacement(page, nav, false);
    await expect(nav.getByRole("link")).toHaveCount(7);
    const links = await nav.getByRole("link").all();
    for (const link of links) {
      await expect(link).toBeInViewport({ ratio: 1 });
      expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    }
    await noOverflow(page);
    await capture(page, `operator-navigation-${suffix}`);
    await nav.getByRole("link", { name: "Providers", exact: true }).click();
    await current(nav, "Providers");
    await page.goBack();
    await current(nav, "Access requests");

    const menu = await openAccountWithKeyboard(page, trigger, "Profile");
    await trigger.click();
    await menu.getByRole("link", { name: "Change password" }).click();
    await expect(page.getByLabel("Current password", { exact: true })).toBeVisible();
    const sections = page.getByRole("navigation", { name: "Account sections" });
    await current(sections, "Password");
    await sections.getByRole("link", { name: "Profile" }).click();
    await current(sections, "Profile");
    await page.goBack();
    await current(sections, "Password");
    await expect(nav.locator("a[aria-current]")).toHaveCount(0);
    await accessibility(page);
    await trigger.click();
    await current(menu, "Change password");
    expect((await menu.boundingBox())!.y).toBeGreaterThanOrEqual((await nav.boundingBox())!.y + (await nav.boundingBox())!.height);
    await accessibility(page, ".operator-shell__chrome");
    await capture(page, `operator-account-navigation-${suffix}`);
    await header.getByRole("link", { name: "Zonited Operator Dashboard" }).click();
    await expect(menu).toHaveCount(0);
    await current(nav, "Overview");
  });
}

test("retries a transient session failure at the original address without prompting for sign-in", async ({ page, arrange }) => {
  await arrange({ multipleZones: true });
  await page.setViewportSize(phone);
  let unavailable = true;
  await page.route("**/api/app/v1/auth/session", route => unavailable
    ? route.fulfill({ status: 503, json: { detail: "Sign-in is unavailable." } }) : route.fallback());
  await page.goto("/app/offerings?zone_id=east");
  await expect(page.getByText("Zonited is unavailable")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toHaveCount(0);
  unavailable = false;
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.getByRole("link", { name: "East Courtyard, view My Zonities" })).toBeVisible();
  await expect(page).toHaveURL(/\/app\/offerings\?zone_id=east$/);
});

test("provider account options remain reachable by keyboard in a short viewport", async ({ page, arrange }) => {
  await arrange();
  await page.setViewportSize({ width: 320, height: 300 });
  await page.goto("/provider/notifications");
  const trigger = page.getByRole("button", { name: `${business} account` });
  await trigger.focus();
  await page.keyboard.press("Enter");
  const menu = page.getByRole("group", { name: "Account options" });
  const signOut = menu.getByRole("button", { name: "Sign out" });
  await expect(menu.getByRole("link", { name: "Profile" })).toBeInViewport({ ratio: 1 });
  for (const option of await menu.locator("a, button").all()) {
    await page.keyboard.press("Tab");
    await expect(option).toBeFocused();
  }
  await expect(signOut).toBeInViewport({ ratio: 1 });
  await noOverflow(page);
  await capture(page, "provider-account-navigation-short");
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
});
