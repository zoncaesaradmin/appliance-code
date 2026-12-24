import { fileURLToPath } from "node:url";
import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const creative = fileURLToPath(new URL("../../../offering-svc/internal/commerce/seed/water-can.jpg", import.meta.url));

test("operator creates and places an advertisement from the library", async ({ page, arrange }) => {
  await arrange({ journey: "advertisements" });
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/operator/advertisements");
  const main = page.getByRole("main");
  const library = main.getByRole("region", { name: "Ad library" });
  await expect(main.getByRole("heading", { level: 1, name: "Advertisements" })).toBeVisible();
  await expect(library.getByRole("heading", { name: "Water can delivery" })).toBeVisible();
  await expect(main.getByLabel("Title", { exact: true })).toHaveCount(0);
  await expect(library.locator("img")).toHaveCount(2);
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-ad-library-320");

  const createButton = main.getByRole("button", { name: "New advertisement" });
  await createButton.click();
  const dialog = page.getByRole("dialog", { name: "New advertisement" });
  await expect(dialog.getByLabel("Title")).toBeFocused();
  await dialog.getByLabel("Title").fill("Courtyard notice");
  await dialog.getByLabel("Advertisement image").setInputFiles(creative);
  await expect(dialog.locator("img")).toBeVisible();
  await dialog.getByRole("button", { name: "Create advertisement" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(createButton).toBeFocused();
  const created = library.getByRole("listitem").filter({ has: page.getByRole("heading", { name: "Courtyard notice" }) });
  await expect(created.locator("img")).toBeVisible();
  await expect(created.getByText("Ready", { exact: true })).toBeVisible();

  await created.getByRole("button", { name: "Edit Courtyard notice" }).click();
  const edit = page.getByRole("dialog", { name: "Edit advertisement" });
  await edit.getByLabel("Title").fill("Courtyard update");
  await edit.getByLabel("Customer destination").selectOption("custom");
  await edit.getByRole("textbox", { name: "Link", exact: true }).fill("/app/memberships");
  await edit.getByLabel("Sponsored label").check();
  await edit.getByRole("button", { name: "Save advertisement" }).click();
  await expect(edit).toHaveCount(0);
  const updated = library.getByRole("listitem").filter({ has: page.getByRole("heading", { name: "Courtyard update" }) });
  await expect(updated.getByText("/app/memberships", { exact: true })).toBeVisible();
  await expect(updated.getByText("Sponsored", { exact: true })).toBeVisible();

  await main.getByRole("button", { name: "Zonity placements" }).click();
  const placements = main.getByRole("region", { name: "Zonity placements" });
  await placements.getByRole("searchbox", { name: "Find a Zonity" }).fill("greenwood");
  await placements.getByRole("button", { name: "Search", exact: true }).click();
  const picker = placements.getByRole("combobox", { name: "Zonity", exact: true });
  await expect(picker.getByRole("option", { name: "Oak Court" })).toHaveCount(0);
  await picker.selectOption("greenwood");
  const list = placements.getByRole("region", { name: "Greenwood Residency dashboard advertisements" });
  await list.getByRole("button", { name: "Move down Water can delivery" }).click();
  await list.getByRole("combobox", { name: "Add from library" }).selectOption({ label: "Courtyard update" });
  await list.getByRole("button", { name: "Hide here Bills" }).click();
  await main.getByRole("button", { name: "Ad library", exact: true }).click();
  await main.getByRole("button", { name: "Zonity placements" }).click();
  await expect(list.getByText("Unsaved changes", { exact: true })).toBeVisible();
  const save = page.waitForRequest(request => request.method() === "PUT" &&
    new URL(request.url()).pathname === "/api/v1/operator/zonities/greenwood/advertisements");
  await list.getByRole("button", { name: "Save Zonity list" }).click();
  expect((await save).postDataJSON()).toEqual({ version: 1, advertisements: [
    { id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", enabled: false },
    { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", enabled: true },
    { id: "cccccccccccccccccccccccccccccccc", enabled: true },
  ] });
  await expect(list.getByRole("status").filter({ hasText: "Zonity advertisements saved." })).toBeVisible();
  await expect(list.getByText("Hidden in this Zonity")).toBeVisible();
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-ad-placements-320", { fullPage: true });

  await page.setViewportSize({ width: 1440, height: 900 });
  await noOverflow(page);
  await capture(page, "operator-ad-placements-1440", { fullPage: true });
  await main.getByRole("button", { name: "Ad library", exact: true }).click();
  await expect(library.locator("img")).toHaveCount(3);
  await noOverflow(page);
  await capture(page, "operator-ad-library-1440");

  await updated.getByRole("button", { name: "Delete Courtyard update" }).click();
  const confirmation = page.getByRole("dialog", { name: "Delete advertisement?" });
  await expect(confirmation).toContainText("every Zonity");
  await confirmation.getByRole("button", { name: "Delete advertisement" }).click();
  await expect(updated).toHaveCount(0);
  await expect(createButton).toBeFocused();
});

test("operator retries an image upload without creating a duplicate ad", async ({ page, arrange }) => {
  await arrange({ journey: "advertisements" });
  let creates = 0;
  let uploads = 0;
  await page.route(/\/api\/v1\/operator\/advertisements(?:\/[0-9a-f]+\/image)?$/, async route => {
    const method = route.request().method();
    if (method === "POST") creates++;
    if (method === "PUT" && ++uploads === 1) {
      await route.fulfill({ status: 503, json: { detail: "Image upload failed" } });
      return;
    }
    await route.fallback();
  });
  await page.goto("/operator/advertisements");
  await page.getByRole("button", { name: "New advertisement" }).click();
  const editor = page.getByRole("dialog");
  await editor.getByLabel("Title").fill("Resident meeting");
  await editor.getByLabel("Advertisement image").setInputFiles(creative);
  await editor.getByRole("button", { name: "Create advertisement" }).click();
  await expect(editor.getByRole("alert")).toContainText("Image upload failed");
  await expect(editor.getByText("The ad details were saved. Retry to upload the image.")).toBeVisible();
  await editor.getByRole("button", { name: "Save advertisement" }).click();
  await expect(editor).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Resident meeting" })).toHaveCount(1);
  expect(creates).toBe(1);
  expect(uploads).toBe(2);
});
