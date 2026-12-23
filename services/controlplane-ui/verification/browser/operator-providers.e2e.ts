import type { Page } from "@playwright/test";
import { accessibility, capture, expect, noOverflow, test } from "./fixtures";
import { assignmentPhone, terraceCommons, transferPhone } from "./operator-provider-fixtures";

const providersRoute = "/operator/providers";
const assignmentsEndpoint = "/api/v1/operator/providers/zonity-administrators";
const invalidMember = "+12025550103";

function nextAssignment(page: Page) {
  return page.waitForResponse(response =>
    response.request().method() === "PUT" && new URL(response.url()).pathname === assignmentsEndpoint);
}

for (const size of [{ width: 360, height: 800 }, { width: 768, height: 1024 }, { width: 1440, height: 900 }]) {
  test(`operator provider assignments at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "providers", failRead: true, failUpdate: true });
    await page.setViewportSize(size);
    const writes: unknown[] = [];
    let reads = 0;
    page.on("request", request => {
      if (new URL(request.url()).pathname !== assignmentsEndpoint) return;
      if (request.method() === "PUT") writes.push(request.postDataJSON());
      if (request.method() === "GET") reads++;
    });
    await page.goto(providersRoute);
    const main = page.getByRole("main");
    const network = main.getByRole("region", { name: "Provider network" });
    await expect(main.getByRole("heading", { name: "Providers", level: 1 })).toBeVisible();
    await expect(network.getByRole("alert")).toContainText("Could not load provider network");
    await expect(network.getByText("No providers yet.")).toHaveCount(0);
    await network.getByRole("button", { name: "Retry provider network" }).click();
    await expect(network.getByText("Greenwood Laundry", { exact: true })).toBeInViewport();
    await expect(network.getByRole("listitem").filter({ hasText: "Lakeside Repairs" })).toContainText("Inactive");
    expect(reads).toBe(0);
    await noOverflow(page);
    await capture(page, `operator-providers-${size.width}`);

    await main.getByRole("button", { name: "Zonity administrators" }).click();
    const assignments = main.getByRole("region", { name: "Zonity administrators" });
    await expect(assignments.getByRole("alert")).toContainText("Could not load Zonities");
    await expect(assignments.getByText("No matching Zonities.")).toHaveCount(0);
    await assignments.getByRole("button", { name: "Retry Zonities" }).click();
    await expect(assignments.getByText("Unassigned", { exact: true })).toBeVisible();
    await assignments.getByRole("button", { name: "More Zonities" }).click();
    await expect(assignments.getByText("Ridge Court Apartments and East Courtyard Residences")).toBeVisible();
    await assignments.getByRole("button", { name: "Previous Zonities" }).click();
    await expect(assignments.getByText(terraceCommons.name, { exact: true })).toBeVisible();

    const search = assignments.getByRole("searchbox", { name: "Find a Zonity" });
    await expect(search).toBeHidden();
    await assignments.getByText("Look up by name", { exact: true }).click();
    await search.fill("Missing");
    await search.press("Enter");
    await expect(assignments.getByText("No matching Zonities.")).toBeVisible();
    await search.fill("Terrace");
    await assignments.getByRole("button", { name: "Search", exact: true }).click();

    const row = assignments.getByRole("listitem").filter({ hasText: terraceCommons.name });
    const openAssign = row.getByRole("button", { name: "Assign administrator for Terrace Commons" });
    await openAssign.focus();
    await page.keyboard.press("Enter");
    const phone = row.getByRole("textbox", { name: "Administrator mobile number", exact: true });
    const assign = row.getByRole("button", { name: "Assign administrator", exact: true });
    await expect(phone).toBeFocused();
    await phone.fill("2025550101");
    await assign.click();
    await expect(row.getByRole("alert")).toContainText("Enter + followed by the country code");
    await expect(phone).toHaveValue("2025550101");
    expect(writes).toHaveLength(0);
    await phone.fill(invalidMember);
    const membershipFailure = nextAssignment(page);
    await assign.click();
    expect((await membershipFailure).status()).toBe(403);
    await expect(row.getByRole("alert")).toContainText("must be an active member");
    await expect(phone).toHaveValue(invalidMember);
    await phone.fill(assignmentPhone);
    await capture(page, `operator-assignment-${size.width}`);

    const assignmentSaved = nextAssignment(page);
    await assign.click();
    expect((await assignmentSaved).status()).toBe(200);
    await expect(row.getByRole("status").filter({ hasText: "Administrator assigned." })).toBeVisible();
    await expect(network.getByText("Terrace Commons Administration", { exact: true })).toBeVisible();

    const openTransfer = row.getByRole("button", { name: "Transfer administrator for Terrace Commons" });
    await expect(openTransfer).toBeFocused();
    await openTransfer.click();
    await expect(row.getByText("The previous primary administrator will lose access to Terrace Commons Administration.")).toBeVisible();
    const transferInput = row.getByRole("textbox", { name: "New administrator mobile number" });
    const transfer = row.getByRole("button", { name: "Transfer administrator", exact: true });
    await transferInput.fill(transferPhone);
    const conflict = nextAssignment(page);
    await transfer.click();
    expect((await conflict).status()).toBe(409);
    await expect(row.getByRole("alert")).toContainText("The Zonity assignment changed");
    await expect(transferInput).toHaveValue(transferPhone);
    await expect(transfer).toBeDisabled();
    await row.getByRole("alert").scrollIntoViewIfNeeded();
    if (size.width === 1440) await accessibility(page);
    await capture(page, `operator-transfer-conflict-${size.width}`);
    const latest = row.getByRole("button", { name: "Use latest assignment" });
    await latest.click();
    await expect(transfer).toBeEnabled();
    expect(writes).toHaveLength(3);
    const transferSaved = nextAssignment(page);
    await transfer.click();
    expect((await transferSaved).status()).toBe(200);
    await expect(row.getByRole("status").filter({ hasText: "Administrator transferred." })).toBeVisible();
    expect(writes).toEqual([
      { zonity_id: terraceCommons.id, phone: invalidMember, revision: "unassigned" },
      { zonity_id: terraceCommons.id, phone: assignmentPhone, revision: "unassigned" },
      { zonity_id: terraceCommons.id, phone: transferPhone, revision: "terrace:1" },
      { zonity_id: terraceCommons.id, phone: transferPhone, revision: "terrace:2" }
    ]);
    await expect(openTransfer).toBeFocused();
    await noOverflow(page);
  });
}

test("operator provider assignments reflow with a long Zonity name at 320px", async ({ page, arrange }) => {
  await arrange({ journey: "providers" });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto(providersRoute);
  await page.getByRole("button", { name: "Zonity administrators", exact: true }).click();
  const assignments = page.getByRole("region", { name: "Zonity administrators" });
  const lookup = assignments.getByText("Look up by name", { exact: true });
  await expect(lookup).toHaveCSS("min-block-size", "44px");
  await lookup.click();
  const search = assignments.getByRole("button", { name: "Search", exact: true });
  await expect(search).toHaveCSS("height", "44px");
  await expect(assignments.getByRole("searchbox", { name: "Find a Zonity" })).toHaveCSS("height", "44px");
  const more = assignments.getByRole("button", { name: "More Zonities" });
  await expect(more).toHaveCSS("padding-inline-start", "16px");
  await more.click();
  const row = assignments.getByRole("listitem").filter({ hasText: "Ridge Court Apartments and East Courtyard Residences" });
  const openTransfer = row.getByRole("button", { name: "Transfer administrator for Ridge Court Apartments and East Courtyard Residences" });
  await openTransfer.click();
  await expect(row.getByRole("textbox", { name: "New administrator mobile number" })).toBeFocused();
  await expect(row.getByRole("button", { name: "Transfer administrator", exact: true })).toHaveCSS("min-block-size", "44px");
  await expect(row.getByRole("button", { name: "Cancel" })).toHaveCSS("padding-inline-start", "16px");
  await noOverflow(page);
  await accessibility(page);
  await row.getByRole("button", { name: "Cancel" }).scrollIntoViewIfNeeded();
  await capture(page, "operator-assignment-actions-320");
  await row.getByRole("button", { name: "Cancel" }).click();
  await expect(openTransfer).toBeFocused();
});
