import type { Page } from "@playwright/test";
import { accessibility, business, capture, expect, longLocality, noOverflow, test } from "./fixtures";

async function checkFrame(page: Page, title: string | RegExp, wide = false) {
  const main = page.getByRole("main");
  const width = page.viewportSize()!.width;
  const mobile = width === 320;
  const heading = main.getByRole("heading", { level: 1, name: title });
  await expect(heading).toBeVisible();
  await expect(heading).toHaveCSS("font-size", mobile ? "26px" : "36px");
  await expect(heading).toHaveCSS("font-weight", "700");
  await expect(main.locator(".workspace-page").first()).toHaveCSS("row-gap", mobile ? "16px" : "24px");
  await expect(main).toHaveCSS("padding-inline-start", mobile ? "20px" : "56px");
  await expect(main).toHaveCSS("padding-inline-end", mobile ? "20px" : "56px");
  const bounds = await main.evaluate(element => {
    const { paddingLeft, paddingRight } = getComputedStyle(element);
    return { contentWidth: element.clientWidth - parseFloat(paddingLeft) - parseFloat(paddingRight), left: element.getBoundingClientRect().left };
  });
  const measure = mobile ? 280 : wide ? 992 : 736;
  expect(bounds.contentWidth).toBe(measure);
  expect(bounds.left).toBeCloseTo(mobile ? 0 : (width - measure - 112) / 2, 1);
  await noOverflow(page);
}

for (const viewport of [{ width: 320, height: 760 }, { width: 1440, height: 900 }]) {
  test(`customer discovery and service detail share the page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ longName: true, activeOrder: true });
    await page.setViewportSize(viewport);
    await page.goto("/app/offerings");
    await checkFrame(page, "Services near you");
    const service = page.getByRole("link", { name: "Laundry pickup" });
    await expect(page.getByText(longLocality, { exact: true })).toBeInViewport({ ratio: 1 });
    await expect(service).toBeInViewport({ ratio: 1 });
    expect((await service.boundingBox())!.y).toBeLessThan((await page.getByRole("complementary", { name: "Active order" }).boundingBox())!.y);
    await capture(page, `customer-discovery-layout-${viewport.width}`);
    await service.click();
    await checkFrame(page, /Laundry pickup.*Greenwood Laundry/);
    await accessibility(page);
    await capture(page, `customer-service-layout-${viewport.width}`);
  });

  test(`provider Menus and Profile share the page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/menus");
    await checkFrame(page, "Offering menus");
    await expect(page.getByRole("heading", { level: 2, name: "Laundry pickup", exact: true })).toHaveCSS("font-size", "18px");
    await expect(page.getByRole("button", { name: "Add item to Laundry pickup" })).toBeInViewport({ ratio: 1 });
    await capture(page, `provider-menus-layout-${viewport.width}`);
    await page.getByRole("button", { name: `${business} account` }).click();
    await page.getByRole("link", { name: "Profile", exact: true }).click();
    await checkFrame(page, "Profile");
    await expect(page.getByRole("button", { name: "Add provider" })).toBeInViewport({ ratio: 1 });
    await expect(page.locator("main .workspace-form")).toHaveCSS("width", viewport.width === 320 ? "280px" : "640px");
    await accessibility(page);
    await capture(page, `provider-profile-layout-${viewport.width}`);

    await page.context().grantPermissions(["geolocation"]);
    await page.context().setGeolocation({ latitude: 12.97, longitude: 77.59 });
    let joined = false;
    await page.route(url => url.pathname === "/api/provider/v1/provider/eligible-zonities", route => route.fulfill({
      json: { zonities: joined ? [{ id: "greenwood", name: "Greenwood Residency" }] : [] },
    }));
    await page.getByRole("button", { name: "Add provider" }).click();
    await expect(page.getByRole("combobox", { name: "Provider type" })).toHaveValue("internal");
    await expect(page.getByRole("link", { name: "Find and join a Zonity (new tab)" })).toHaveAttribute("href", "/app/discover");
    await page.getByRole("button", { name: "Use current location" }).click();
    await expect(page.getByText("No nearby Zonities available to manage.", { exact: false })).toBeVisible();
    const request = page.getByRole("button", { name: "Request to manage" });
    const checkAgain = page.getByRole("button", { name: "Check again" });
    await expect(request).toBeDisabled();
    await checkAgain.evaluate(button => button.scrollIntoView({ block: "center" }));
    await expect(checkAgain).toBeInViewport({ ratio: 1 });
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-internal-zonity-empty-${viewport.width}`);
    joined = true;
    await checkAgain.click();
    const zonities = page.getByRole("combobox", { name: "Managed Zonity" });
    await expect(zonities.getByRole("option", { name: "Greenwood Residency" })).toBeAttached();
    await expect(checkAgain).toBeFocused();
    await zonities.selectOption("greenwood");
    await expect(request).toBeEnabled();
  });

  test(`operator Overview and Account share the wider page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "overview" });
    await page.setViewportSize(viewport);
    await page.goto("/operator");
    await checkFrame(page, "Overview", true);
    const pending = page.getByRole("region", { name: "Pending requests" });
    const shortcuts = page.getByRole("navigation", { name: "Shortcuts" });
    await expect(pending.getByRole("heading")).toHaveCSS("font-size", "18px");
    await expect(pending).toHaveCSS("row-gap", "12px");
    await expect(pending.getByRole("link", { name: "Open request queue" })).toBeInViewport({ ratio: 1 });
    const queue = (await pending.boundingBox())!;
    const side = (await shortcuts.boundingBox())!;
    if (viewport.width === 320) expect(side.y).toBeGreaterThan(queue.y);
    else {
      expect(side.y).toBeCloseTo(queue.y, 1);
      expect(side.x).toBeGreaterThan(queue.x);
    }
    await capture(page, `operator-overview-layout-${viewport.width}`);
    await page.getByRole("button", { name: "fixture-operator account" }).click();
    await page.getByRole("link", { name: "Change password" }).click();
    await checkFrame(page, "fixture-operator", true);
    await expect(page.getByRole("navigation", { name: "Account sections" }).getByRole("link", { name: "Password", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("heading", { level: 2, name: "Change password", exact: true })).toHaveCSS("font-size", "18px");
    await expect(page.locator("main .workspace-form-width")).toHaveCSS("width", viewport.width === 320 ? "280px" : "640px");
    await accessibility(page);
    await capture(page, `operator-account-layout-${viewport.width}`);
  });
}
