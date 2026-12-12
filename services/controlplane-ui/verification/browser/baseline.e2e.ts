import { capture, expect, test } from "./fixtures";

test("capture operator outreach", async ({ page, arrange }) => {
  await arrange({ journey: "outreach" });
  for (const size of [{ width: 360, height: 800 }, { width: 1440, height: 900 }]) {
    await page.setViewportSize(size);
    await page.goto("/operator/outreach");
    await expect(page.getByRole("textbox", { name: "Phone numbers" })).toBeVisible();
    await capture(page, `operator-outreach-${size.width}`);
  }
});

test("capture operator providers", async ({ page, arrange }) => {
  await arrange({ journey: "providers" });
  for (const size of [{ width: 360, height: 800 }, { width: 1440, height: 900 }]) {
    await page.setViewportSize(size);
    await page.goto("/operator/providers");
    await expect(page.getByText("Greenwood Laundry", { exact: true })).toBeVisible();
    await capture(page, `operator-providers-${size.width}`);
    await page.getByRole("button", { name: "Zonity administrators", exact: true }).click();
    await page.getByRole("button", { name: "Assign administrator for Terrace Commons" }).click();
    await expect(page.getByRole("textbox", { name: "Administrator mobile number" })).toBeVisible();
    await capture(page, `operator-assign-${size.width}`);
  }
});

for (const [journey, path, settled] of [
  ["users", "/operator/users", "mira.operations"],
  ["overview", "/operator", "Greenwood Laundry"],
  ["requests", "/operator/providers/requests", "Greenwood Laundry"],
  ["catalog", "/operator/offerings", "Resident concierge"]
] as const) {
  test(`capture operator ${journey}`, async ({ page, arrange }) => {
    await arrange({ journey });
    for (const size of [{ width: 360, height: 800 }, { width: 1440, height: 900 }]) {
      await page.setViewportSize(size);
      await page.goto(path);
      await expect(page.locator("main").getByText(settled, { exact: true }).first()).toBeVisible();
      await capture(page, `operator-${journey}-${size.width}`);
    }
  });
}

for (const [journey, path, settled] of [
  ["activity", "/app/activity", "Laundry pickup · Completed"],
  ["checkout", "/app/cart", "Review order"],
  ["menus", "/provider/menus", "Wash and fold"],
  ["coverage", "/provider/zonities", "Greenwood Residency"]
] as const) {
  test(`capture commerce ${journey}`, async ({ page, arrange }) => {
    await arrange({ journey });
    for (const size of [{ width: 360, height: 800 }, { width: 1440, height: 900 }]) {
      await page.setViewportSize(size);
      await page.goto(path);
      await expect(page.locator("main").getByText(settled, { exact: journey !== "activity" })).toBeVisible();
      if (journey === "checkout") await page.getByRole("button", { name: "Review order" }).click();
      await capture(page, `${journey}-${size.width}`);
    }
  });
}

test("capture customer, provider and operator routes", async ({ page, arrange }) => {
  await arrange({ operator: true, activeOrder: true });
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/app/offerings");
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await capture(page, "customer-360");

  await page.goto("/provider/work");
  await expect(page.locator("summary").filter({ hasText: "Laundry pickup" })).toBeVisible();
  await capture(page, "provider-360");

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/app/offerings");
  await expect(page.getByRole("link", { name: "Laundry pickup" })).toBeVisible();
  await capture(page, "customer-1440");

  await page.goto("/provider/work");
  await expect(page.locator("summary").filter({ hasText: "Laundry pickup" })).toBeVisible();
  await capture(page, "provider-1440");

  await page.goto("/operator/offerings");
  await expect(page.getByText("Laundry pickup", { exact: true })).toBeVisible();
  await capture(page, "operator-1440");
});
