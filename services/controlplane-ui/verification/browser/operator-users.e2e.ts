import type { Page } from "@playwright/test";
import { accessibility, capture, expect, noOverflow, test } from "./fixtures";
import { existingOperator, newOperator } from "./operator-users-fixtures";

const endpoint = "/api/v1/operators";
const fixturePassword = "  browser-fixture-password  ";

function operatorResponse(page: Page, method: "GET" | "POST", status: number) {
  return page.waitForResponse(response =>
    new URL(response.url()).pathname === endpoint && response.request().method() === method && response.status() === status);
}

for (const size of [{ width: 360, height: 800 }, { width: 768, height: 1024 }, { width: 1440, height: 900 }]) {
  test(`operator users lists, creates and recovers at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "users", failRead: true, failRefresh: true });
    await page.setViewportSize(size);
    const calls: string[] = [];
    page.on("request", request => {
      if (new URL(request.url()).pathname === endpoint) calls.push(request.method());
    });
    await page.goto("/operator/users");
    const main = page.getByRole("main");
    const team = main.getByRole("region", { name: "Team members" });
    const add = main.getByRole("button", { name: "Add operator user" });
    const form = main.getByRole("region", { name: "New operator user" });
    await expect(main.getByRole("heading", { level: 1, name: "Operator users" })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Operator workspace" }).getByRole("link", { name: "Team" }))
      .toHaveAttribute("aria-current", "page");
    await expect(team.getByRole("alert")).toContainText("Could not load operator users");
    await expect(team.getByText("No operator users yet.")).toHaveCount(0);
    await expect(add).toBeInViewport();
    await team.getByRole("button", { name: "Retry operator users" }).click();
    const existing = team.getByRole("listitem").filter({ hasText: existingOperator });
    await expect(existing).toBeInViewport();
    await expect(existing).toContainText("Active");
    await expect(existing).toContainText("Mira Rao");
    await expect(team.getByRole("listitem").filter({ hasText: "former.on-call.operator" })).toContainText("Disabled");
    await expect(form).toHaveCount(0);
    await noOverflow(page);
    await capture(page, `operator-users-${size.width}`);

    await add.focus();
    await page.keyboard.press("Enter");
    const username = form.getByLabel("Username", { exact: true });
    const password = form.getByLabel("Password", { exact: true });
    const submit = form.getByRole("button", { name: "Create operator user" });
    await expect(username).toBeFocused();
    await username.fill(existingOperator);
    await password.fill(fixturePassword);
    const rejected = operatorResponse(page, "POST", 400);
    await submit.click();
    await rejected;
    await expect(form.getByRole("alert")).toContainText("That username is already in use.");
    await expect(username).toHaveValue(existingOperator);
    await expect(password).toHaveValue(fixturePassword);
    await expect(password).toHaveAttribute("type", "password");
    await form.getByRole("alert").scrollIntoViewIfNeeded();
    if (size.width === 1440) await accessibility(page);
    await capture(page, `operator-user-duplicate-${size.width}`);

    const typedName = newOperator.toUpperCase();
    await username.fill(`  ${typedName}  `);
    const created = operatorResponse(page, "POST", 201);
    await submit.click();
    expect((await created).request().postDataJSON()).toEqual({ username: typedName, password: fixturePassword });
    const saved = main.getByRole("status").filter({ hasText: `Created operator user ${newOperator}.` });
    await expect(saved).toHaveClass(/workspace-feedback--success/);
    await expect(form).toHaveCount(0);
    await expect(team.getByRole("alert")).toContainText("Could not refresh operator users");
    await expect(team.getByRole("listitem").filter({ hasText: newOperator })).toContainText("Active");
    await expect(add).toBeFocused();
    await capture(page, `operator-user-saved-refresh-error-${size.width}`);
    await team.getByRole("button", { name: "Retry operator users" }).click();
    await expect(main.getByRole("alert")).toHaveCount(0);
    await expect(saved).toBeVisible();
    await expect(team.getByText(newOperator, { exact: true })).toBeVisible();
    expect(calls).toEqual(["GET", "GET", "POST", "POST", "GET", "GET"]);

    await add.click();
    await expect(username).toHaveValue("");
    await expect(password).toHaveValue("");
    await form.getByRole("button", { name: "Cancel" }).click();
    await expect(add).toBeFocused();
  });
}

test("operator users read-only list reflows at 320px", async ({ page, arrange }) => {
  await arrange({ journey: "users", readOnly: true, longName: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/operator/users");
  const main = page.getByRole("main");
  await expect(main.getByRole("listitem")).toHaveCount(2);
  await expect(main.getByRole("button", { name: "Add operator user" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Team", exact: true })).toHaveAttribute("aria-current", "page");
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-users-read-only-320");
});

test("operator users distinguishes a confirmed empty list", async ({ page, arrange }) => {
  await arrange({ journey: "users", empty: true });
  await page.goto("/operator/users");
  const team = page.getByRole("region", { name: "Team members" });
  await expect(team.getByText("No operator users yet.")).toBeVisible();
  await expect(team.getByRole("alert")).toHaveCount(0);
});

test("operator account password fields use the workspace control sizing", async ({ page, arrange }) => {
  await arrange({ operator: true });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/account/password");
  const password = page.getByLabel("Current password", { exact: true });
  await expect(password).toHaveCSS("height", "44px");
  await expect(password).toHaveCSS("padding-inline-start", "12px");
  await expect(password).toHaveCSS("border-radius", "12px");
  await noOverflow(page);
});
