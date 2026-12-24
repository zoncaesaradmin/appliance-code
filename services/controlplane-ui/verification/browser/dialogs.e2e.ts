import type { Locator, Page } from "@playwright/test";
import { accessibility, capture, expect, expectIconControl, locality, noOverflow, test } from "./fixtures";

const menuProducts = "/api/provider/v1/offering/menu-products";
const transfers = "/api/v1/operator/providers/zonity-administrators";

async function checkDialog(page: Page, dialog: Locator, primary: Locator) {
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate(node => node.matches(":modal"))).toBe(true);
  await expect(dialog.locator(".workspace-dialog__header")).toHaveCSS("display", "flex");
  await expectIconControl(dialog.getByRole("button", { name: "Close", exact: true }), "Close");
  await expect(primary).toHaveCSS("min-block-size", "44px");
  await expect(dialog.locator(".workspace-dialog__actions")).toHaveCSS("gap", "8px");
  await noOverflow(page);
  await accessibility(page);
}

async function checkFocusReturn(dialog: Locator, opener: Locator) {
  await expect(dialog).toHaveCount(0);
  await expect(opener).toBeFocused();
}

for (const size of [{ width: 320, height: 720 }, { width: 1440, height: 900 }]) {
  test(`configuration backup can be saved and reviewed at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ operator: true });
    await page.route("**/api/v1/auth/session", route => route.fulfill({ json: {
      operatorUserId: "backup-admin", username: "backup-admin", domain: "local",
      authMethod: "password", permissions: ["system.read", "system.operate"],
    } }));
    await page.route("**/api/v1/appliance/setup-state", route => route.fulfill({ json: { activeProfile: "storage" } }));
    await page.route("**/api/v1/notifications", route => route.fulfill({ json: { notifications: [] } }));
    const path = "/api/v1/system-backups/configuration";
    const backup = {
      id: "archive-configuration-fixture", scope: "configuration", status: "ready",
      archive: { createdAt: "2026-12-20T10:00:00Z" },
    };
    let saved = false;
    let restores = 0;
    await page.route(`**${path}`, route => {
      if (route.request().method() === "POST") {
        saved = true;
        return route.fulfill({ status: 201, json: backup });
      }
      return route.fulfill({ json: {
        backups: saved ? [backup] : [],
        unavailable: saved ? ["archive-unavailable-fixture"] : [],
      } });
    });
    await page.route(`**${path}/restore-preview`, route => {
      expect(route.request().postDataJSON()).toEqual({ archiveId: backup.id });
      return route.fulfill({ json: {
        confirmation: "reviewed",
        current: { customProfiles: 0, dnsRecords: 0 },
        incoming: { customProfiles: 1, dnsRecords: 3, desiredProfileId: "storage", metadataVersion: "1.0.0" },
      } });
    });
    await page.route(`**${path}/restore`, route => {
      expect(route.request().postDataJSON()).toEqual({ archiveId: backup.id, confirmation: "reviewed" });
      restores++;
      if (restores === 1) {
        return route.fulfill({ status: 409, json: { title: "Review a new restore preview", status: 409 } });
      }
      return route.fulfill({ status: 201, json: {
        scope: "configuration", revisionId: "restored-revision", status: "applied",
        applyMessage: "persisted desired configuration reconciled",
      } });
    });
    await page.setViewportSize(size);
    await page.goto("/admin/backup-restore");
    await expect(page.getByText("No configuration backups saved.")).toBeVisible();
    await page.getByRole("button", { name: "Save configuration backup" }).press("Enter");
    await expect(page.getByText("Configuration backup saved.")).toBeVisible();
    const unavailable = page.getByText("archive-unavailable-fixture");
    await expect(unavailable).toBeVisible();
    await unavailable.scrollIntoViewIfNeeded();
    await noOverflow(page);
    await capture(page, `configuration-backup-inventory-${size.width}`);
    const opener = page.getByRole("button", { name: /Review restore for/ });
    await opener.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Restore configuration" });
    await expect(dialog.getByRole("button", { name: "Close" })).toBeFocused();
    await expectIconControl(dialog.getByRole("button", { name: "Close" }), "Close");
    await expect(dialog.getByText("0 → 3")).toBeVisible();
    await noOverflow(page);
    await accessibility(page, "dialog");
    await capture(page, `configuration-backup-restore-${size.width}`);
    await page.keyboard.press("Escape");
    await checkFocusReturn(dialog, opener);
    expect(restores).toBe(0);

    await opener.press("Enter");
    const restore = dialog.getByRole("button", { name: "Restore configuration" });
    await restore.press("Enter");
    await expect(dialog.getByRole("alert")).toContainText("Review a new restore preview");
    await dialog.getByRole("button", { name: "Review again" }).press("Enter");
    await expect(restore).toBeEnabled();
    await restore.press("Enter");
    await expect(page.getByText("Configuration restored as revision restored-revision.")).toBeVisible();
    await checkFocusReturn(dialog, opener);
    expect(restores).toBe(2);

    const revision = { id: "system-configuration", schemaVersion: "1", payload: { settings: "x".repeat(200_000) } };
    await page.route(`**${path}/export`, route => {
      expect(route.request().postDataJSON()).toEqual({});
      return route.fulfill({ status: 201, json: revision });
    });
    const operation = { id: "recovery-fixture", status: "succeeded" };
    await page.route("**/api/v1/system-backups/recovery-fixture", route => route.fulfill({ json: operation }));
    await page.route("**/api/v1/system-backups", route => {
      const request = route.request().postDataJSON();
      expect(Object.keys(request)).toEqual(["archive"]);
      const archive = JSON.parse(Buffer.from(request.archive, "base64").toString("utf8"));
      expect(archive.manifest.revisionId).toBe(revision.id);
      expect(Buffer.from(archive.ciphertext, "base64").length).toBeGreaterThan(200_000);
      return route.fulfill({ status: 202, json: operation });
    });
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Take system backup" }).press("Enter");
    expect((await download).suggestedFilename()).toMatch(/^archive-[a-f0-9]+\.key$/);
    await expect(page.getByText("System backup recovery-fixture was accepted.")).toBeVisible();
  });

  test(`customer Zonity picker traps focus and closes at ${size.width}px`, async ({ page, context, arrange }) => {
    await arrange();
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
    await page.route("**/api/app/v1/onboarding/nearby", route => route.fulfill({ json: {
      zones: [{ id: "joinable-greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0 }]
    } }));
    await page.setViewportSize(size);
    await page.goto("/app/memberships");
    const opener = page.getByRole("button", { name: "Join a Zonity", exact: true });
    await opener.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
    const close = dialog.getByRole("button", { name: "Close" });
    const request = dialog.getByRole("button", { name: "Request access" });
    await expect(close).toBeFocused();
    await opener.evaluate(node => (node as HTMLButtonElement).focus());
    await expect(close).toBeFocused();
    const zone = dialog.getByRole("radio", { name: new RegExp(locality) });
    await expect(zone).toBeVisible();
    await page.keyboard.press("Tab");
    await expect(zone).toBeFocused();
    await page.keyboard.press("Space");
    await expect(zone).toBeChecked();
    await expect(request).toBeEnabled();
    await checkDialog(page, dialog, request);
    await capture(page, `customer-zonity-dialog-${size.width}`);
    if (process.env.UI_COMPARE && size.width === 320) await expect(page).toHaveScreenshot("customer-zonity-dialog-320.png");
    await page.keyboard.press("Escape");
    await checkFocusReturn(dialog, opener);

    await opener.click();
    if (size.width === 1440) await page.mouse.click(8, 8);
    else await close.click();
    await checkFocusReturn(dialog, opener);
  });

  test(`provider deletion confirms, recovers and returns focus at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus", failUpdate: true });
    await page.setViewportSize(size);
    await page.goto("/provider/menus");
    const opener = page.getByRole("button", { name: "Actions for Wash and fold" });
    const dialog = page.getByRole("dialog", { name: "Delete menu item?" });
    const cancel = dialog.getByRole("button", { name: "Cancel" });
    const remove = dialog.getByRole("button", { name: "Delete item" });
    const requests: unknown[] = [];
    page.on("request", request => {
      if (request.method() === "DELETE" && new URL(request.url()).pathname === menuProducts) requests.push(request.postDataJSON());
    });
    const open = async () => {
      await opener.click();
      await page.getByRole("menuitem", { name: "Delete item" }).click();
      await expect(cancel).toBeFocused();
    };
    await open();
    await checkDialog(page, dialog, remove);
    await capture(page, `provider-delete-dialog-${size.width}`);
    if (process.env.UI_COMPARE && size.width === 320) await expect(page).toHaveScreenshot("provider-delete-dialog-320.png");
    await cancel.press("Enter");
    await checkFocusReturn(dialog, opener);
    await open();
    await page.keyboard.press("Escape");
    await checkFocusReturn(dialog, opener);
    expect(requests).toEqual([]);

    await open();
    let releaseDelete!: () => void;
    const gate = new Promise<void>(resolve => { releaseDelete = resolve; });
    await page.route(`**${menuProducts}`, async route => { await gate; await route.fallback(); }, { times: 1 });
    await remove.click();
    try {
      await expect(dialog.getByRole("status")).toHaveText("Deleting item…");
      await page.keyboard.press("Escape");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByRole("button", { name: "Close" })).toBeDisabled();
      await expect(cancel).toBeDisabled();
    } finally {
      releaseDelete();
    }
    await expect(dialog.getByRole("alert")).toContainText("Temporarily unavailable");
    await expect(remove).toBeEnabled();
    await capture(page, `provider-delete-retry-${size.width}`);
    await remove.click();
    await expect(dialog).toHaveCount(0);
    await expect(opener).toHaveCount(0);
    await expect(page.getByLabel("Laundry pickup menu", { exact: true })).toBeFocused();
    await expect(page.getByRole("status").filter({ hasText: "Item deleted." })).toBeVisible();
    expect(requests).toEqual(Array(2).fill({ provider_id: "laundry-shop", offering_slug: "laundry", product_id: "wash-and-fold" }));
  });

  test(`operator transfer explains the change and returns focus at ${size.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "providers" });
    await page.setViewportSize(size);
    await page.goto("/operator/providers");
    await page.getByRole("button", { name: "Zonity administrators", exact: true }).click();
    await page.getByRole("button", { name: "More Zonities" }).click();
    const zone = "Ridge Court Apartments and East Courtyard Residences";
    const opener = page.getByRole("button", { name: `Transfer administrator for ${zone}`, exact: true });
    const dialog = page.getByRole("dialog", { name: "Transfer administrator", exact: true });
    const phone = dialog.getByRole("textbox", { name: "New administrator mobile number" });
    const transfer = dialog.getByRole("button", { name: "Transfer administrator", exact: true });
    let writes = 0;
    page.on("request", request => {
      if (request.method() === "PUT" && new URL(request.url()).pathname === transfers) writes++;
    });
    await opener.press("Enter");
    await expect(phone).toBeFocused();
    await expect(dialog).toHaveAccessibleDescription(new RegExp(`${zone}.*will lose access to Ridge Court Administration`));
    await checkDialog(page, dialog, transfer);
    await phone.fill("2025550101");
    await transfer.click();
    await expect(phone).toBeFocused();
    await expect(dialog.getByRole("alert")).toContainText("Enter + followed by the country code");
    await capture(page, `operator-transfer-dialog-${size.width}`);
    if (process.env.UI_COMPARE && size.width === 320) await expect(page).toHaveScreenshot("operator-transfer-dialog-320.png");
    await dialog.getByRole("button", { name: "Close", exact: true }).click();
    await checkFocusReturn(dialog, opener);

    await opener.click();
    await expect(phone).toBeFocused();
    await expect(phone).toHaveValue("");
    await page.keyboard.press("Escape");
    await checkFocusReturn(dialog, opener);
    expect(writes).toBe(0);
  });
}

test("customer dialog keeps actions reachable while a long locality list scrolls", async ({ page, context, arrange }) => {
  await arrange();
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
  await page.route("**/api/app/v1/onboarding/nearby", route => route.fulfill({ json: {
    zones: Array.from({ length: 12 }, (_, i) => ({ id: `court-${i}`, name: `Greenwood East Courtyard ${i + 1}`,
      latitude: 12.97, longitude: 77.59, distance_km: i / 10 }))
  } }));
  await page.setViewportSize({ width: 320, height: 430 });
  await page.goto("/app/memberships");
  const opener = page.getByRole("button", { name: "Join a Zonity", exact: true });
  await opener.click();
  const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
  const close = dialog.getByRole("button", { name: "Close" });
  const request = dialog.getByRole("button", { name: "Request access" });
  const last = dialog.getByRole("radio", { name: /Greenwood East Courtyard 12/ });
  await last.check();
  await expect(last).toBeChecked();
  await expect(request).toBeInViewport({ ratio: 1 });
  await expect(close).toBeInViewport({ ratio: 1 });
  await noOverflow(page);
  await capture(page, "customer-zonity-dialog-short");
  await close.click();
  await checkFocusReturn(dialog, opener);
});

for (const viewport of [{ width: 320, height: 720 }, { width: 1440, height: 900 }]) {
  test(`members select and retain the complete unit name at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange();
    await page.setViewportSize(viewport);
    const unit = { id: "unit-001", name: "SB-001" };
    let selected: typeof unit | undefined;
    let failedRead = false;
    await page.route("**/api/app/v1/onboarding/memberships", route => route.fulfill({ json: { memberships: [
      { zone_id: "greenwood", operator_account_id: "test-operator", zone_type: "residential", membership_type: "resident",
        name: locality, has_unit_directory: true, unit_name: selected?.name }
    ] } }));
    await page.route("**/api/app/v1/onboarding/units?*", route => {
      expect(new URL(route.request().url()).searchParams.get("zonity_id")).toBe("greenwood");
      if (route.request().method() === "PUT") {
        expect(route.request().postDataJSON()).toEqual({ unit_id: unit.id });
        selected = unit;
        return route.fulfill({ json: selected });
      }
      if (!failedRead) {
        failedRead = true;
        return route.fulfill({ status: 503, json: { detail: "The unit directory is unavailable." } });
      }
      return route.fulfill({ json: { units: [unit, { id: "other-001", name: "Maple-001" }], selected } });
    });

    await page.goto("/app/memberships");
    const opener = page.getByRole("button", { name: `Your unit in ${locality}`, exact: true });
    await opener.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Your unit" });
    await dialog.getByRole("button", { name: /retry units/i }).click();
    await expect(dialog.getByRole("group", { name: "Units" })).toBeVisible();
    await expect(dialog.getByRole("button", { name: "001", exact: true })).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Maple-001", exact: true })).toBeVisible();
    const tile = dialog.getByRole("button", { name: "SB-001", exact: true });
    await expect(tile).toHaveCSS("min-block-size", "44px");
    await tile.click();
    const confirm = dialog.getByRole("button", { name: "Confirm SB-001", exact: true });
    await checkDialog(page, dialog, confirm);
    await capture(page, `complete-unit-name-picker-${viewport.width}`);
    await confirm.press("Enter");
    await checkFocusReturn(dialog, page.getByRole("button", { name: `SB-001, your unit in ${locality}` }));
    await page.reload();
    await expect(page.getByRole("button", { name: `SB-001, your unit in ${locality}` })).toHaveText("SB-001");
  });
}
