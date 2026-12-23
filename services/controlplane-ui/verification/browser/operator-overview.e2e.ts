import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const overviewPath = "/operator";
const overviewEndpoint = "/api/v1/operator/overview";

for (const size of [{ width: 360, height: 800 }, { width: 768, height: 1024 }, { width: 1440, height: 900 }]) {
  test(`operator overview recovers and navigates at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "overview", failRead: true });
    await page.setViewportSize(size);
    const operatorReads: string[] = [];
    page.on("request", request => {
      const path = new URL(request.url()).pathname;
      if (request.method() === "GET" && path.startsWith("/api/v1/operator/")) operatorReads.push(path);
    });
    await page.goto(overviewPath);
    const main = page.getByRole("main");
    const pending = main.getByRole("region", { name: "Pending requests" });
    const queue = main.getByRole("link", { name: "Open request queue" });
    const shortcuts = main.getByRole("navigation", { name: "Shortcuts" });
    await expect(main.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
    await expect(pending.getByRole("alert")).toContainText("Could not load overview");
    await expect(pending.getByText("No pending access requests.")).toHaveCount(0);
    await expect(main.getByRole("region", { name: "Network summary" })).toHaveCount(0);
    await expect(queue).toBeInViewport();
    await expect(shortcuts.getByRole("link", { name: /^Providers/ })).toHaveAttribute("href", "/operator/providers");
    await expect(shortcuts.getByRole("link", { name: /^Products & services/ })).toHaveAttribute("href", "/operator/offerings");
    await expect(shortcuts.getByRole("link", { name: /^Advertisements/ })).toHaveAttribute("href", "/operator/advertisements");
    expect(operatorReads).toEqual([overviewEndpoint]);
    await capture(page, `operator-overview-retry-${size.width}`);

    await pending.getByRole("button", { name: "Retry overview" }).click();
    const recent = pending.getByRole("list", { name: "Recent pending access requests" });
    await expect(recent.getByRole("listitem")).toHaveCount(2);
    await expect(recent.getByText("Greenwood Laundry", { exact: true })).toBeInViewport();
    await expect(recent.getByRole("listitem").first()).toContainText("laundry");
    await expect(pending.getByText("2", { exact: true })).toBeVisible();
    await expect(pending.getByRole("alert")).toHaveCount(0);
    await expect(shortcuts.getByRole("link", { name: /^Products & services/ })).toBeInViewport();
    expect(operatorReads).toEqual([overviewEndpoint, overviewEndpoint]);
    await noOverflow(page);
    if (size.width === 1440) await accessibility(page);
    await capture(page, `operator-overview-${size.width}`);

    await queue.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/operator\/providers\/requests$/);
    await expect(main.getByRole("heading", { level: 1, name: "Access requests" })).toBeVisible();
    await expect(main.getByText("Greenwood Laundry", { exact: true })).toBeVisible();
    await page.goBack();
    await expect(main.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();

    await shortcuts.getByRole("link", { name: /^Providers/ }).click();
    await expect(page).toHaveURL(/\/operator\/providers$/);
    await expect(main.getByRole("heading", { level: 1, name: "Providers" })).toBeVisible();
    await page.goBack();
    await shortcuts.getByRole("link", { name: /^Products & services/ }).click();
    await expect(page).toHaveURL(/\/operator\/offerings$/);
    await expect(main.getByRole("heading", { level: 1, name: "Products & services" })).toBeVisible();
  });
}

test("operator overview distinguishes an empty queue from an unavailable provider count at 320px", async ({ page, arrange }) => {
  await arrange({ journey: "overview", empty: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto(overviewPath);
  const pending = page.getByRole("region", { name: "Pending requests" });
  await expect(pending.getByText("No pending access requests.")).toBeVisible();
  await expect(pending.getByText("0", { exact: true })).toBeVisible();
  const network = page.getByRole("region", { name: "Network summary" });
  await expect(network.getByText("Unavailable", { exact: true })).toBeVisible();
  await expect(network.getByText("2", { exact: true })).toBeVisible();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-overview-empty-320");
});
