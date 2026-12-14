import type { Locator } from "@playwright/test";
import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const workspaces = [
  { journey: "checkout", path: "/app/cart", nav: "Activity", destination: "Activity", first: "Continue browsing" },
  { journey: "menus", path: "/provider/menus", nav: "Work", destination: "Work", first: "Zonities we serve" },
  { journey: "catalog", path: "/operator/offerings", nav: "Offering requests", destination: "Offering access requests", first: "Laundry pickup for external providers" }
] as const;

async function expectFieldContrast(field: Locator) {
  const ratios = await field.evaluate(node => {
    const rgb = (value: string) => value.match(/[\d.]+/g)!.map(Number);
    const over = (color: number[], background: number[]) => {
      const alpha = color[3] ?? 1;
      return background.map((channel, i) => alpha * color[i] + (1 - alpha) * channel);
    };
    const luminance = (color: number[]) => color.slice(0, 3).map(channel => channel / 255)
      .map(channel => channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4)
      .reduce((sum, channel, i) => sum + channel * [0.2126, 0.7152, 0.0722][i], 0);
    const ratio = (a: number[], b: number[]) => {
      const values = [luminance(a), luminance(b)];
      return (Math.max(...values) + 0.05) / (Math.min(...values) + 0.05);
    };

    const style = getComputedStyle(node);
    const ancestors = [];
    for (let parent = node.parentElement; parent; parent = parent.parentElement) {
      const background = getComputedStyle(parent).backgroundColor;
      ancestors.unshift(rgb(background));
    }
    const surface = ancestors.reduce((background, color) => over(color, background), [255, 255, 255]);
    const fill = over(rgb(style.backgroundColor), surface);
    return {
      boundary: ratio(over(rgb(style.borderTopColor), fill), surface),
      text: ratio(over(rgb(style.color), fill), fill),
      focus: ratio(over(rgb(style.outlineColor), surface), surface)
    };
  });
  expect(ratios.boundary).toBeGreaterThanOrEqual(3);
  expect(ratios.text).toBeGreaterThanOrEqual(4.5);
  expect(ratios.focus).toBeGreaterThanOrEqual(3);
}

for (const viewport of [{ width: 320, height: 720 }, { width: 1440, height: 900 }]) {
  for (const workspace of workspaces) {
    test(`${workspace.journey} workspace supports keyboard bypass and route focus at ${viewport.width}px`, async ({ page, arrange }) => {
      await arrange({ journey: workspace.journey });
      await page.setViewportSize(viewport);
      await page.goto(workspace.path);
      const main = page.getByRole("main").and(page.locator("#workspace-main"));
      const skip = page.getByRole("link", { name: "Skip to main content", exact: true });
      await expect(main).toBeVisible();
      await page.keyboard.press("Tab");
      await expect(skip).toBeFocused();
      await expect(skip).toBeInViewport({ ratio: 1 });
      await expect(skip).toHaveCSS("outline-style", "solid");
      await expect(skip).toHaveCSS("outline-color", workspace.journey === "catalog" ? "rgb(226, 207, 213)" : "rgb(73, 109, 80)");
      await capture(page, `${workspace.journey}-skip-link-${viewport.width}`);
      await page.keyboard.press("Enter");
      await expect(main).toBeFocused();
      await page.keyboard.press("Tab");
      const firstControl = main.getByRole(workspace.journey === "catalog" ? "switch" : "link", { name: workspace.first, exact: true });
      await expect(firstControl).toBeFocused();

      if (workspace.journey === "catalog") {
        const initial = await firstControl.getAttribute("aria-checked");
        await page.keyboard.press("Space");
        await expect(firstControl).toHaveAccessibleName(workspace.first);
        await expect(firstControl).not.toHaveAttribute("aria-checked", initial!);
        await expect(firstControl).toBeFocused();
      }
      if (workspace.journey === "checkout") {
        await main.getByRole("button", { name: "Review order" }).press("Enter");
        await expect(main.getByRole("heading", { name: "Review your order" })).toBeFocused();
        await page.keyboard.press("Tab");
        const notes = main.getByRole("textbox", { name: "Additional instructions (optional)" });
        await expect(notes).toBeFocused();
        await expect(notes).toHaveCSS("outline-style", "solid");
        await expectFieldContrast(notes);
        await page.keyboard.press("Tab");
        const place = main.getByRole("button", { name: "Place order", exact: true });
        await expect(place).toBeFocused();
        await expect(place).toBeInViewport({ ratio: 1 });
        if (viewport.width === 320) {
          const bottomNav = page.getByRole("navigation", { name: "Customer workspace" });
          const target = (await place.boundingBox())!;
          expect(target.y + target.height).toBeLessThanOrEqual((await bottomNav.boundingBox())!.y);
        }
        await capture(page, `customer-checkout-keyboard-${viewport.width}`);
      }

      const link = page.getByRole("navigation", { name: /workspace$/ }).getByRole("link", { name: workspace.nav, exact: true });
      await link.press("Enter");
      await expect(main.getByRole("heading", { name: workspace.destination, exact: true, level: 1 })).toBeVisible();
      await expect(main).toBeFocused();
      await accessibility(page);
      await noOverflow(page);
      await page.goBack();
      await expect(main).toBeFocused();
      await expect(page).toHaveURL(new RegExp(workspace.path + "$"));
    });
  }

  test(`customer quantity updates retain a keyboard destination at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "checkout" });
    await page.setViewportSize(viewport);
    await page.goto("/app/offerings/laundry");
    const remove = page.getByRole("button", { name: "Remove one Wash and fold 1 kg", exact: true });
    const add = page.getByRole("button", { name: "Add Wash and fold 1 kg", exact: true });
    const increment = page.getByRole("button", { name: "Add one Wash and fold 1 kg", exact: true });
    await remove.press("Enter");
    await expect(add).toBeFocused();
    await expect(add).toBeEnabled();
    await page.keyboard.press("Enter");
    await expect(increment).toBeFocused();
    await expect(increment).toBeEnabled();

    await page.getByRole("link", { name: "Cart, 1 item" }).press("Enter");
    await page.getByRole("button", { name: "Remove one Wash and fold", exact: true }).press("Enter");
    await expect(page.getByText("Your cart is empty.")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Cart", exact: true })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Continue browsing" })).toBeFocused();
  });

  test(`operator user form has visible and readable keyboard focus at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "users" });
    await page.setViewportSize(viewport);
    await page.goto("/operator/users");
    const add = page.getByRole("button", { name: "Add operator user", exact: true });
    await add.press("Enter");
    const username = page.getByRole("textbox", { name: "Username", exact: true });
    await expect(username).toBeFocused();
    await expectFieldContrast(username);
    await accessibility(page);
    await capture(page, `operator-user-form-keyboard-${viewport.width}`);
  });

  test(`provider menu lets Tab leave row actions and restores editor focus at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/menus");
    const more = page.getByRole("button", { name: "Actions for Wash and fold" });
    const edit = page.getByRole("menuitem", { name: "Edit", exact: true });
    await more.press("ArrowDown");
    await expect(edit).toBeFocused();
    await page.keyboard.press("Shift+Tab");
    await expect(more).toBeFocused();
    await expect(edit).toHaveCount(0);
    await more.press("ArrowDown");
    await page.keyboard.press("Tab");
    await expect(edit).toHaveCount(0);
    await expect(more).not.toBeFocused();
    await more.press("ArrowDown");
    await page.keyboard.press("Enter");
    const item = page.getByRole("textbox", { name: "Item name" });
    await expect(item).toBeFocused();
    await expectFieldContrast(item);
    await accessibility(page);
    const cancel = page.getByRole("button", { name: "Cancel", exact: true });
    await cancel.press("Enter");
    await expect(more).toBeFocused();
    await expect(more).toHaveCSS("outline-style", "solid");
    await capture(page, `provider-editor-focus-return-${viewport.width}`);
  });
}
