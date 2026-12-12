import type { Page } from "@playwright/test";
import { accessibility, business, capture, expect, locality, noOverflow, test } from "./fixtures";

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
  await feedback.fill("Pickup was straightforward.");
  const send = page.getByRole("button", { name: "Send feedback" });
  await send.click();
  await expect(page.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(feedback).toHaveValue("Pickup was straightforward.");
  await capture(page, "activity-feedback-retry-360");
  await send.click();
  await expect(page.getByText("Feedback saved.")).toBeVisible();
  await expect(page.getByText(/Could not refresh activity/)).toBeVisible();
  const edit = page.getByRole("button", { name: "Edit feedback" });
  await expect(edit).toBeDisabled();
  await page.getByRole("button", { name: "Retry activity" }).click();
  await edit.click();
  await expect(feedback).toHaveValue("Pickup was straightforward.");
  await feedback.fill("Unsaved correction");
  await page.getByRole("button", { name: "Cancel" }).click();
  await edit.click();
  await expect(feedback).toHaveValue("Pickup was straightforward.");
});

test("checkout requires a fresh review after a quote change and opens Activity after confirmation", async ({ page, arrange }) => {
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
  const review = page.getByRole("button", { name: "Review order" });
  const place = page.getByRole("button", { name: "Place order" });
  await expect(place).toHaveCount(0);
  await review.click();
  await expect(page.getByRole("heading", { name: "Review your order" })).toBeFocused();
  const details = page.getByRole("textbox", { name: "Additional instructions (optional)" });
  await details.fill("Collect from reception.");
  await inspectLayouts(page, "checkout-review");
  await place.click();
  await expect(page.getByRole("alert")).toContainText("Review the updated order");
  await expect(page.getByRole("alert")).toBeFocused();
  await expect(page.getByText(/₹178/)).toBeVisible();
  await expect(place).toHaveCount(0);
  await expect(page.getByText("Order placed.")).toHaveCount(0);
  await capture(page, "checkout-changed-quote-360");
  await review.click();
  await expect(details).toHaveValue("Collect from reception.");
  await expect(page.getByRole("alert")).toHaveCount(0);
  await place.click();
  await expect(page.getByText("Order placed.")).toBeVisible();
  expect(submissions.map(entry => entry.instructions)).toEqual(["Collect from reception.", "Collect from reception."]);
  expect(new Set(submissions.map(entry => entry.key)).size).toBe(2);
  await page.getByRole("link", { name: "View activity" }).click();
  await expect(page).toHaveURL(/\/app\/activity$/);
  await expect(page.locator("summary").filter({ hasText: "Laundry pickup" })).toContainText("Submitted");
});

test("checkout retries the same reviewed intent after an unavailable response", async ({ page, arrange }) => {
  await arrange({ journey: "checkout", failUpdate: true, retryCheckout: true });
  const keys: string[] = [];
  page.on("request", request => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/offering/v1/purchases")
      keys.push(request.headers()["idempotency-key"]);
  });
  await page.setViewportSize(phone);
  await page.goto("/app/cart");
  await page.getByRole("button", { name: "Review order" }).click();
  const place = page.getByRole("button", { name: "Place order" });
  await place.click();
  await expect(page.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(page.getByText("Order placed.")).toHaveCount(0);
  await expect(place).toBeEnabled();
  expect(keys).toHaveLength(1);
  await place.click();
  await expect(page.getByText("Order placed.")).toBeVisible();
  expect(keys).toEqual([keys[0], keys[0]]);
});

test("Menus retries reads and keeps a new item draft after a failed save", async ({ page, arrange }) => {
  await arrange({ journey: "menus", failRead: true, failUpdate: true, failRefresh: true });
  await page.setViewportSize(phone);
  await page.goto("/provider/menus");
  await expect(page.getByRole("heading", { name: "Offering menus" })).toBeVisible();
  await expect(page.locator("main").getByText(business, { exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Zonities we serve" })).toHaveAttribute("href", "/provider/zonities");
  await page.getByRole("button", { name: "Retry offering menu" }).click();
  await page.getByRole("button", { name: /^Wash and fold ₹/ }).click();
  await expect(page.getByRole("list", { name: "Wash and fold variants" })).toBeVisible();
  await inspectLayouts(page, "provider-menus");
  await page.getByRole("button", { name: "Add item to Laundry pickup" }).click();
  const name = page.getByRole("textbox", { name: "Item name" });
  await expect(name).toBeFocused();
  await name.fill("Wash and fold for large household loads");
  await page.getByRole("textbox", { name: "Variant name" }).fill("5 kg");
  const price = page.getByRole("textbox", { name: "Price", exact: true });
  await price.fill("349");
  const save = page.getByRole("button", { name: "Save item" });
  await save.click();
  await expect(page.locator("form").getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(page.getByText(/Could not refresh offering menu/)).toBeVisible();
  await expect(price).toHaveValue("349");
  await expect(save).toBeDisabled();
  await expect(page.getByRole("button", { name: "Cancel" })).toBeEnabled();
  await capture(page, "provider-menu-save-retry-360");
  await page.getByRole("button", { name: "Retry offering menu" }).click();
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
  await expect(page.getByText("Outside serving radius")).toBeVisible();
  const row = page.getByRole("list", { name: "Zonities", exact: true }).getByRole("listitem").filter({ hasText: locality });
  await row.locator("summary").press("Enter");
  const toggle = row.getByRole("switch", { name: /Laundry pickup/ });
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await inspectLayouts(page, "provider-coverage");
  await toggle.click();
  await expect(row.getByRole("alert")).toContainText("Temporarily unavailable");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await capture(page, "provider-coverage-retry-360");
  await toggle.click();
  await expect(row.getByRole("status")).toContainText("Coverage saved.");
  await expect(page.getByText(/Could not refresh zonity coverage/)).toBeVisible();
  await expect(row.locator("details")).toHaveAttribute("open", "");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(toggle).toBeDisabled();
  await capture(page, "provider-coverage-refresh-retry-360");
  await page.getByRole("button", { name: "Retry zonity coverage" }).click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(row.locator("summary")).toContainText("1 enabled");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "false");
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
