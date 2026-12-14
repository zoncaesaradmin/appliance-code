import { accessibility, capture, expect, noOverflow, test } from "./fixtures";
import { outreachChannel, outreachEndpoint, outreachPhones } from "./operator-outreach-fixtures";
import type { OperatorOutreachRequest } from "../../src/workspaces/console/api/types";

const outreachPath = "/operator/outreach";

for (const size of [{ width: 360, height: 800 }, { width: 768, height: 1024 }, { width: 1440, height: 900 }]) {
  test(`operator outreach sends and recovers at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "outreach", failUpdate: true });
    await page.setViewportSize(size);
    const writes: OperatorOutreachRequest[] = [];
    page.on("request", request => {
      if (new URL(request.url()).pathname === outreachEndpoint && request.method() === "POST") {
        writes.push(request.postDataJSON());
      }
    });
    await page.goto("/operator/offerings");
    const tab = page.getByRole("navigation", { name: "Operator workspace" }).getByRole("link", { name: "Outreach", exact: true });
    await tab.click();
    await expect(page).toHaveURL(/\/operator\/outreach$/);
    await expect(tab).toHaveAttribute("aria-current", "page");
    const main = page.getByRole("main");
    const form = main.getByRole("form", { name: "Send onboarding message" });
    const phones = form.getByRole("textbox", { name: "Phone numbers" });
    const consent = form.getByRole("checkbox", { name: /every recipient has opted in/i });
    const send = form.getByRole("button", { name: /^send /i });
    await expect(main.getByRole("heading", { level: 1, name: "Customer outreach" })).toBeVisible();
    await expect(send).toBeInViewport();
    await noOverflow(page);
    await capture(page, `operator-outreach-${size.width}`);

    await phones.fill(`+${outreachPhones.accepted}`);
    await send.click();
    await expect(form.getByRole("alert")).toContainText("Correct the invalid phone numbers");
    await expect(phones).toBeFocused();
    const recipients = `${outreachPhones.accepted},${outreachPhones.accepted}\n${outreachPhones.skipped},${outreachPhones.rejected},${outreachPhones.unconfirmed}`;
    await phones.fill(recipients);
    await send.click();
    await expect(form.getByRole("alert")).toContainText("Confirm recipient opt-in");
    await expect(consent).toBeFocused();
    expect(writes).toHaveLength(0);
    await consent.check();
    await expect(send).toHaveText("Send to 4 recipients");
    await send.click();

    const results = main.getByRole("region", { name: "Send results" });
    const row = (phone: string) => results.getByRole("listitem").filter({ hasText: `+${phone}` });
    await expect(results.getByRole("status")).toHaveText("1 accepted · 1 skipped · 1 rejected · 1 unconfirmed");
    await expect(results.getByRole("listitem")).toHaveCount(4);
    await expect(row(outreachPhones.accepted)).toContainText("Accepted");
    await expect(row(outreachPhones.skipped)).toContainText("This customer already belongs to a Zonity.");
    await expect(row(outreachPhones.rejected)).toContainText("Choose a configured customer WhatsApp channel.");
    await expect(row(outreachPhones.unconfirmed)).toContainText("Unconfirmed");
    await expect(phones).toHaveValue(recipients);
    await expect(send).toBeDisabled();
    expect(writes).toEqual(Object.values(outreachPhones).map(phone => ({ phone: `+${phone}`, opt_in_confirmed: true })));
    const retry = results.getByRole("button", { name: "Retry rejected recipients" });
    await retry.scrollIntoViewIfNeeded();
    if (size.width === 1440) await accessibility(page);
    await noOverflow(page);
    await capture(page, `operator-outreach-recovery-${size.width}`);

    await form.getByText("Choose a WhatsApp channel", { exact: true }).click();
    await form.getByRole("textbox", { name: "WhatsApp channel ID" }).fill(`  ${outreachChannel}  `);
    await retry.click();
    await expect(results.getByRole("status")).toHaveText("2 accepted · 1 skipped · 0 rejected · 1 unconfirmed");
    await expect(row(outreachPhones.rejected)).toContainText("Accepted");
    await expect(row(outreachPhones.unconfirmed)).toContainText("Unconfirmed");
    await expect(retry).toHaveCount(0);
    expect(writes).toHaveLength(5);
    expect(writes[4]).toEqual({ phone: `+${outreachPhones.rejected}`, channel_id: outreachChannel, opt_in_confirmed: true });
    await capture(page, `operator-outreach-after-retry-${size.width}`);
  });
}

test("operator outreach reflows at 320px and requires consent for an edited list", async ({ page, arrange }) => {
  await arrange({ journey: "outreach" });
  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto(outreachPath);
  const form = page.getByRole("form", { name: "Send onboarding message" });
  const phones = form.getByRole("textbox", { name: "Phone numbers" });
  const consent = form.getByRole("checkbox");
  await form.getByRole("button", { name: "Send onboarding message" }).click();
  await expect(phones).toBeFocused();
  await expect(phones).toHaveAttribute("aria-invalid", "true");
  await expect(phones).toHaveCSS("border-top-color", "rgb(180, 35, 24)");
  await expect(consent).toHaveCSS("inline-size", "20px");
  await expect(form.locator("label").filter({ has: page.getByRole("checkbox") })).toHaveCSS("min-block-size", "44px");
  await phones.fill(outreachPhones.accepted);
  await form.getByText("Every recipient has opted in to this onboarding message.").click();
  await expect(consent).toBeChecked();
  await phones.fill(outreachPhones.skipped);
  await expect(consent).not.toBeChecked();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-outreach-controls-320", { fullPage: true });
});

test("operator outreach keeps the send form behind the existing permission", async ({ page, arrange }) => {
  await arrange({ journey: "outreach", readOnly: true });
  await page.goto(outreachPath);
  await expect(page.getByRole("alert")).toContainText("Your account does not have permission");
  await expect(page.getByRole("form", { name: "Send onboarding message" })).toHaveCount(0);
  await expect(page.getByRole("navigation", { name: "Operator workspace" }).getByRole("link", { name: "Outreach", exact: true })).toHaveCount(0);
});

test("operator outreach stops queued sends after leaving the screen", async ({ page, arrange }) => {
  await arrange({ journey: "outreach" });
  await page.goto(outreachPath);
  const offerings = page.getByRole("heading", { level: 1, name: "Platform offerings" });
  await page.route(`**${outreachEndpoint}`, async route => {
    await offerings.waitFor();
    await route.fallback();
  }, { times: 1 });
  const form = page.getByRole("form", { name: "Send onboarding message" });
  await form.getByRole("textbox", { name: "Phone numbers" }).fill(`${outreachPhones.accepted},${outreachPhones.skipped}`);
  await form.getByRole("checkbox").check();
  const first = page.waitForRequest(request => new URL(request.url()).pathname === outreachEndpoint);
  await form.getByRole("button", { name: "Send to 2 recipients" }).click();
  const request = await first;
  expect(request.postDataJSON().phone).toBe(`+${outreachPhones.accepted}`);
  const next = page.waitForRequest(candidate => new URL(candidate.url()).pathname === outreachEndpoint, { timeout: 750 });
  const stopped = expect(next).rejects.toThrow(/timeout/i);
  await page.getByRole("navigation", { name: "Operator workspace" }).getByRole("link", { name: "Offerings", exact: true }).click();
  await expect(offerings).toBeVisible();
  expect((await request.response())?.status()).toBe(200);
  await stopped;
});
