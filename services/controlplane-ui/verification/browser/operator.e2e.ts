import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const requestRoute = "/operator/providers/requests";
const catalogRoute = "/operator/offerings";

for (const size of [{ width: 360, height: 800 }, { width: 768, height: 1024 }, { width: 1440, height: 900 }]) {
  test(`operator requests review and recover at ${size.width}`, async ({ page, arrange }) => {
    await arrange({ journey: "requests", failUpdate: true });
    await page.setViewportSize(size);
    await page.goto(requestRoute);
    const main = page.getByRole("main");
    await expect(main.getByRole("heading", { level: 1, name: "Offering access requests" })).toBeVisible();
    const laundry = main.getByRole("listitem").filter({ hasText: "Greenwood Laundry" });
    const summary = laundry.locator("summary");
    await expect(laundry.getByText("Pending", { exact: true })).toHaveClass(/workspace-status--warning/);
    await expect(summary).toBeInViewport();
    await expect(laundry.getByRole("button", { name: "Reject" })).toHaveCount(0);
    await noOverflow(page);
    await capture(page, `operator-requests-${size.width}`);
    if (process.env.UI_COMPARE && size.width === 360) await expect(page).toHaveScreenshot("operator-requests-360.png");

    await summary.focus();
    await page.keyboard.press("Enter");
    const reason = laundry.getByRole("textbox", { name: "Decision reason (optional)" });
    await expect(reason).toBeVisible();
    await reason.fill("  Please include your Saturday pickup hours.  ");
    if (size.width === 1440) await accessibility(page);

    const firstWrite = page.waitForResponse(response =>
      response.request().method() === "POST" && response.url().endsWith("/offering-access-requests/request-laundry"));
    await laundry.getByRole("button", { name: "Reject" }).click();
    const failedReview = await firstWrite;
    expect(failedReview.status()).toBe(503);
    expect(failedReview.request().postDataJSON()).toEqual({
      status: "rejected", version: 3, reason: "Please include your Saturday pickup hours."
    });
    await expect(laundry.getByRole("alert")).toContainText("Temporarily unavailable");
    await expect(laundry.getByText("Pending", { exact: true })).toBeVisible();
    await expect(reason).toHaveValue("  Please include your Saturday pickup hours.  ");
    await laundry.getByRole("alert").scrollIntoViewIfNeeded();
    await capture(page, `operator-requests-retry-${size.width}`);
    await laundry.getByRole("button", { name: "Reload requests" }).click();
    await expect(reason).toHaveValue("  Please include your Saturday pickup hours.  ");
    await laundry.getByRole("button", { name: "Reject" }).click();
    await expect(laundry.getByText("Rejected", { exact: true })).toHaveClass(/workspace-status--error/);
    await expect(laundry.getByRole("status")).toContainText("Offering access rejected for Greenwood Laundry.");
    await expect(laundry.getByText("Please include your Saturday pickup hours.")).toBeVisible();

    const kitchen = main.getByRole("listitem").filter({ hasText: "East Courtyard Kitchen" });
    await kitchen.locator("summary").click();
    await kitchen.getByRole("button", { name: "Approve" }).click();
    await expect(kitchen.getByText("Approved", { exact: true })).toHaveClass(/workspace-status--success/);
    await main.getByRole("button", { name: "Next requests" }).click();
    const history = main.getByRole("listitem").filter({ hasText: "Lakeside Repairs" });
    await history.locator("summary").click();
    await expect(history.getByText("Reviewed by", { exact: true })).toBeVisible();
    await expect(history.getByRole("button", { name: /approve|reject/i })).toHaveCount(0);
    await main.getByRole("button", { name: "Previous requests" }).click();
    await expect(laundry.getByText("Rejected", { exact: true })).toBeVisible();
  });

  test(`operator catalog saves confirmed edits after a conflict at ${size.width}`, async ({ page, arrange }) => {
    await arrange({ journey: "catalog", failRead: true, failUpdate: true });
    await page.setViewportSize(size);
    await page.goto(catalogRoute);
    const main = page.getByRole("main");
    await expect(main.getByRole("heading", { level: 1, name: "Platform offerings" })).toBeVisible();
    await expect(main.getByRole("alert")).toContainText("Could not load offering catalog");
    await main.getByRole("button", { name: "Retry offering catalog" }).click();
    const external = main.getByRole("region", { name: "External provider" });
    const internal = main.getByRole("region", { name: "Internal provider" });
    const externalLaundry = external.getByRole("listitem").filter({ hasText: "Laundry pickup" });
    const externalSwitch = externalLaundry.getByRole("switch");
    const internalSwitch = internal.getByRole("switch", { name: "Laundry pickup for internal providers" });
    await expect(externalSwitch).toBeInViewport();
    await expect(externalSwitch).toHaveCSS("min-block-size", "44px");
    await expect(externalSwitch).toHaveCSS("gap", "8px");
    await expect(page.getByRole("navigation", { name: "Operator workspace" }).getByRole("link", { name: "Offerings", exact: true })).toBeInViewport({ ratio: 1 });
    await expect(internal.getByRole("switch", { name: "Resident concierge for internal providers" })).toBeDisabled();
    await noOverflow(page);
    await capture(page, `operator-catalog-${size.width}`);
    if (size.width === 1440) await accessibility(page);

    const save = main.getByRole("button", { name: "Save service catalog" });
    const discard = main.getByRole("button", { name: "Discard edits" });
    await expect(save).toBeDisabled();
    await externalSwitch.press("Space");
    await expect(externalLaundry).toContainText("Saved as enabled · Will disable on save");
    await expect(internalSwitch).not.toBeChecked();
    await discard.click();
    await expect(externalSwitch).toBeChecked();
    await expect(save).toBeDisabled();
    await externalSwitch.click();
    await internalSwitch.click();
    await expect(main.getByText("2 unsaved changes")).toBeVisible();
    await save.click();

    const conflict = main.getByRole("alert");
    await expect(conflict).toContainText("The saved catalog changed");
    const rebase = main.getByRole("button", { name: "Keep edits on latest catalog" });
    await expect(rebase).toBeEnabled();
    await expect(save).toBeDisabled();
    await expect(externalSwitch).toBeDisabled();
    await expect(externalLaundry).toContainText("Saved as enabled · Will disable on save");
    await conflict.scrollIntoViewIfNeeded();
    await capture(page, `operator-catalog-conflict-${size.width}`);
    await rebase.click();
    await expect(conflict).toHaveCount(0);
    const secondWrite = page.waitForResponse(response =>
      response.request().method() === "PUT" && response.url().endsWith("/operator/offerings"));
    await save.click();
    const saved = await secondWrite;
    expect(saved.status()).toBe(200);
    expect(saved.request().postDataJSON().offerings).toEqual([
      { slug: "laundry", provider_type: "external", enabled: false, version: 4 },
      { slug: "meals", provider_type: "external", enabled: false, version: 8 },
      { slug: "laundry", provider_type: "internal", enabled: true, version: 6 },
      { slug: "concierge", provider_type: "internal", enabled: true, version: 10 }
    ]);
    await expect(main.getByText("Service catalog saved.")).toBeVisible();
    await expect(externalSwitch).not.toBeChecked();
    await expect(internal.getByRole("switch", { name: "Laundry pickup for internal providers" })).toBeChecked();
    await expect(save).toBeDisabled();
  });
}

for (const [journey, route] of [["requests", requestRoute], ["catalog", catalogRoute]] as const) {
  test(`operator ${journey} reflows at 320px`, async ({ page, arrange }) => {
    await arrange({ journey });
    await page.setViewportSize({ width: 320, height: 720 });
    await page.goto(route);
    if (journey === "requests") {
      await page.locator("summary").filter({ hasText: "Greenwood Laundry" }).click();
    } else {
      await expect(page.getByRole("switch", { name: "Laundry pickup for external providers" })).toBeVisible();
    }
    await noOverflow(page);
    await accessibility(page);
  });
}
