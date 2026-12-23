import type { Locator } from "@playwright/test";
import { accessibility, capture, expect, expectIconControl, locality, noOverflow, test } from "./fixtures";

const narrow = { width: 320, height: 720 };
const phone = { width: 360, height: 800 };
const desktop = { width: 1440, height: 900 };
const burgundy = "rgb(127, 29, 61)";
const deepSage = "rgb(73, 109, 80)";

async function expectSquareTarget(button: Locator) {
  await expect(button).toHaveCSS("inline-size", "44px");
  await expect(button).toHaveCSS("block-size", "44px");
}

async function expectAuthButton(button: Locator, background: string) {
  await expect(button).toHaveCSS("background-color", background);
  await expect(button).toHaveCSS("min-block-size", "44px");
  await expect(button).toHaveCSS("border-radius", "12px");
  await expect(button).toHaveCSS("box-shadow", "none");
}

test("discovery puts Back in the page heading and keeps the map action", async ({ page, context, arrange }) => {
  await arrange();
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
  await page.route("**/api/app/v1/onboarding/nearby", route => route.fulfill({ json: {
    zones: [{ id: "greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0 }]
  } }));
  await page.setViewportSize(phone);
  await page.goto("/app/discover");
  const choose = page.getByRole("button", { name: "Choose another location" });
  const heading = page.locator("header").filter({ has: page.getByRole("heading", { name: "Find nearby zonities", exact: true }) });
  const back = heading.getByRole("button", { name: "Back to dashboard" });
  await expectSquareTarget(back);
  await expect(choose).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(choose).toHaveCSS("color", burgundy);
  await expect(choose).toHaveCSS("min-block-size", "44px");
  await capture(page, "discovery-ghost-360");
  await page.setViewportSize(desktop);
  await capture(page, "discovery-ghost-1440");
  await page.setViewportSize(narrow);
  await choose.hover();
  await expect(choose).toHaveCSS("background-color", "rgba(234, 217, 198, 0.48)");
  await choose.focus();
  await page.keyboard.press("Shift+Tab");
  await expect(back).toBeFocused();
  await expect(back).toHaveCSS("outline-color", deepSage);
  await expect(back).toHaveCSS("outline-width", "2px");
  await noOverflow(page);
  await choose.click();
  await expect(page.getByText("Move the pin to choose a different place, then search this location.", { exact: true }).first()).toBeVisible();
  await back.click();
  await expect(page).toHaveURL(/\/app$/);
});

test("full-page Zonity discovery spaces membership selection and request access", async ({ page, context, arrange }) => {
  await arrange();
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
  await page.route("**/api/app/v1/onboarding/nearby", route => route.fulfill({ json: {
    zones: [{ id: "joinable-greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0 }]
  } }));
  await page.setViewportSize(narrow);
  await page.goto("/app/discover");
  const zone = page.getByRole("radio", { name: new RegExp(locality) });
  await zone.press("Space");
  await expect(zone).toBeChecked();
  const membership = page.getByRole("combobox", { name: "Membership type" });
  const request = page.getByRole("button", { name: "Request access" });
  await page.keyboard.press("Tab");
  await expect(membership).toBeFocused();
  await membership.selectOption("non_resident");
  await page.keyboard.press("Tab");
  await expect(request).toBeFocused();

  for (const viewport of [narrow, desktop]) {
    await page.setViewportSize(viewport);
    const field = (await membership.boundingBox())!;
    const button = (await request.boundingBox())!;
    expect(button.y - field.y - field.height).toBeCloseTo(12, 0);
    await noOverflow(page);
    await capture(page, `customer-discovery-membership-${viewport.width}`);
  }
});

test("customer dialog close and footer actions use the shared touch target", async ({ page, context, arrange }) => {
  await arrange();
  await context.grantPermissions(["geolocation"]);
  await context.setGeolocation({ latitude: 12.97, longitude: 77.59 });
  await page.route("**/api/app/v1/onboarding/nearby", route => route.fulfill({ json: {
    zones: [{ id: "joinable-greenwood", name: locality, latitude: 12.97, longitude: 77.59, distance_km: 0 }]
  } }));

  await page.setViewportSize(narrow);
  await page.goto("/app/memberships");
  const open = page.getByRole("button", { name: "Join a Zonity", exact: true });
  await open.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Choose a zonity" });
  const close = dialog.getByRole("button", { name: "Close" });
  const request = dialog.getByRole("button", { name: "Request access" });
  await expect(close).toBeFocused();
  await expectSquareTarget(close);
  await expect(request).toBeDisabled();
  await expect(request).toHaveCSS("min-block-size", "44px");
  await expect(request).toHaveCSS("padding-inline-start", "16px");
  await dialog.getByRole("radio", { name: new RegExp(locality) }).check();
  await expect(request).toBeEnabled();
  const membership = dialog.getByRole("combobox", { name: "Membership type" });
  const field = (await membership.boundingBox())!;
  const button = (await request.boundingBox())!;
  expect(button.y - field.y - field.height).toBeGreaterThanOrEqual(12);
  await noOverflow(page);
  await capture(page, "customer-dialog-controls-320");
  await page.setViewportSize(desktop);
  await capture(page, "customer-dialog-controls-1440");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(open).toBeFocused();
});

for (const viewport of [narrow, desktop]) {
  test(`customer cart keeps centered quantity icons and an announced count at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "checkout" });
    await page.setViewportSize(viewport);
    await page.goto("/app/offerings");
    const cart = page.getByRole("banner").getByRole("link", { name: /^Cart,/ });
    await expectIconControl(cart, "Cart, 1 item");
    await cart.press("Enter");
    await expect(cart).toHaveAttribute("aria-current", "page");
    const quantity = page.getByRole("group", { name: "Quantity for Wash and fold" });
    const removeOne = quantity.getByRole("button", { name: "Remove one Wash and fold" });
    const addOne = quantity.getByRole("button", { name: "Add one Wash and fold" });
    await expectIconControl(removeOne, "Remove one Wash and fold");
    await expectIconControl(addOne, "Add one Wash and fold");
    await expect(quantity).toHaveCSS("column-gap", "8px");
    await expect(quantity).toHaveCSS("flex-wrap", "nowrap");
    await addOne.press("Enter");
    await expect(quantity.locator("output")).toHaveText("2");
    await expect(page.getByText(/₹158/)).toBeVisible();
    await expect(cart).toHaveAccessibleName("Cart, 2 items");
    await expect(removeOne).toBeEnabled();
    await removeOne.press("Enter");
    await expect(quantity.locator("output")).toHaveText("1");
    await noOverflow(page);
    await capture(page, `customer-quantity-${viewport.width}`);
  });

  test(`provider row action icon opens a keyboard menu at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/menus");
    const add = page.getByRole("button", { name: "Add item to Laundry pickup" });
    await expect(add).toHaveCSS("padding-inline-start", "16px");
    const trigger = page.getByRole("button", { name: "Actions for Wash and fold" });
    await expectIconControl(trigger, "Actions for Wash and fold");
    await trigger.press("ArrowDown");
    const edit = page.getByRole("menuitem", { name: "Edit", exact: true });
    await expect(edit).toBeFocused();
    await expect(edit).toHaveCSS("min-block-size", "44px");
    await expect(page.getByRole("menuitem", { name: "Delete item" })).toHaveCSS("min-block-size", "44px");
    await noOverflow(page);
    await capture(page, `provider-row-actions-${viewport.width}`);
    await page.keyboard.press("Escape");
    await expect(trigger).toBeFocused();
    await trigger.press("ArrowDown");
    await edit.press("Enter");
    await expect(page.getByRole("textbox", { name: "Item name" })).toBeFocused();
    const save = page.getByRole("button", { name: "Save item" });
    const cancel = page.getByRole("button", { name: "Cancel" });
    await expect(save).toHaveCSS("padding-inline-start", "16px");
    await expect(cancel).toHaveCSS("padding-inline-start", "16px");
    await cancel.click();
  });

  test(`provider map zoom icons stay centered and keyboard operable at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "coverage" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/settings");
    await page.getByRole("button", { name: "Choose on map" }).click();
    const map = page.getByRole("application", { name: "Provider location map" });
    const zoomIn = map.getByRole("button", { name: "Zoom in", exact: true });
    const zoomOut = map.getByRole("button", { name: "Zoom out", exact: true });
    await expectIconControl(zoomIn, "Zoom in");
    await expectIconControl(zoomOut, "Zoom out");
    const surface = map.locator(".application-location-map__surface");
    const originalGrid = await surface.evaluate(node => getComputedStyle(node).backgroundSize);
    await zoomIn.press("Enter");
    await expect(zoomIn).toBeFocused();
    await expect(zoomIn).toHaveCSS("outline-style", "solid");
    await expect(surface).not.toHaveCSS("background-size", originalGrid);
    await zoomOut.click();
    await expect(surface).toHaveCSS("background-size", originalGrid);
    await noOverflow(page);
    await capture(page, `provider-map-icons-${viewport.width}`);
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(map).toHaveCount(0);
  });
}

for (const audience of [
  { name: "customer", path: "/app", phone: "Mobile number", verify: "Continue" },
  { name: "provider", path: "/provider", phone: "Work mobile number", verify: "Continue to workspace" }
]) {
  test(`${audience.name} sign-in uses the workspace buttons through OTP recovery`, async ({ page, arrange }) => {
    await arrange();
    await page.route(`**/api${audience.path}/v1/auth/session`, route => route.fulfill({ json: { authenticated: false } }));
    let firstAttempt = true;
    await page.route(`**/api${audience.path}/v1/auth/otp/challenges`, route => {
      if (firstAttempt) {
        firstAttempt = false;
        return route.fulfill({ status: 503, json: { detail: "Could not send a code. Try again." } });
      }
      return route.fulfill({ json: { challenge_id: "fixture-challenge" } });
    });

    await page.setViewportSize(narrow);
    await page.goto(`${audience.path}/login`);
    const phoneNumber = page.getByRole("textbox", { name: audience.phone });
    const country = page.getByRole("combobox", { name: /Country code/ });
    const send = page.getByRole("button", { name: "Send verification code" });
    await expectAuthButton(send, burgundy);
    await expect(phoneNumber).toHaveCSS("height", "44px");
    await expect(country).toHaveCSS("height", "44px");
    await phoneNumber.fill("9876501234");
    await page.keyboard.press("Tab");
    await expect(send).toBeFocused();
    await expect(send).toHaveCSS("outline-color", deepSage);
    await page.keyboard.press("Enter");
    await expect(page.getByRole("alert")).toHaveText("Could not send a code. Try again.");
    await expect(phoneNumber).toHaveValue("9876501234");
    await expect(phoneNumber).toHaveAccessibleDescription("Could not send a code. Try again.");
    await expect(send).toBeFocused();
    await accessibility(page);
    await capture(page, `${audience.name}-login-error-320`);
    await page.keyboard.press("Enter");
    await page.mouse.move(0, 0);

    const verify = page.getByRole("button", { name: audience.verify, exact: true });
    const changeNumber = page.getByRole("button", { name: "Use a different number" });
    const code = page.getByRole("textbox", { name: "Six-digit code" });
    await expect(code).toBeFocused();
    await expect(code).toHaveCSS("height", "44px");
    await expectAuthButton(verify, burgundy);
    await expectAuthButton(changeNumber, "rgb(231, 240, 229)");
    await expect(changeNumber).toHaveCSS("color", deepSage);
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `${audience.name}-login-320`, { fullPage: true });
    await page.setViewportSize(desktop);
    await capture(page, `${audience.name}-login-1440`);
    await accessibility(page);
    await changeNumber.press("Enter");
    await expect(phoneNumber).toBeFocused();
    await expect(phoneNumber).toHaveValue("9876501234");
  });
}

test("operator sign-in uses workspace controls and appliance sign-in keeps console styling", async ({ page, arrange }) => {
  await arrange();
  await page.route("**/api/v1/capabilities", route => route.fulfill({ json: { profile: "application-core", capabilities: ["guest-access"] } }));
  await page.setViewportSize(phone);
  await page.goto("/operator/login");
  const signIn = page.getByRole("button", { name: "Sign in to operator workspace" });
  const username = page.getByLabel("Operator username", { exact: true });
  await expect(page.getByRole("main").getByRole("heading", { name: "Operator Workspace", level: 1 })).toBeVisible();
  await expectAuthButton(signIn, burgundy);
  await expect(page.getByLabel("Operator username", { exact: true })).toHaveCSS("height", "44px");
  const remember = page.getByRole("checkbox", { name: /Keep me signed in/ });
  await expect(remember).toHaveCSS("inline-size", "20px");
  await noOverflow(page);
  await accessibility(page);
  await capture(page, "operator-login-360", { fullPage: true });
  await page.setViewportSize(desktop);
  await accessibility(page);
  await capture(page, "operator-login-1440");

  await page.route("**/api/v1/operator/auth/login", route =>
    route.fulfill({ status: 401, json: { detail: "Check your operator username and password." } }));
  await username.fill("fixture-operator");
  await page.getByLabel("Operator password", { exact: true }).fill("fixture-invalid");
  await signIn.press("Enter");
  await expect(page.getByRole("alert")).toHaveText("Check your operator username and password.");
  await expect(signIn).toBeFocused();
  await expect(username).toHaveValue("fixture-operator");
  await capture(page, "operator-login-error-1440");

  await page.goto("/console/login");
  const consoleLogin = page.getByRole("button", { name: "Continue", exact: true });
  const guest = page.getByRole("button", { name: "Continue as guest" });
  await expect(page.getByLabel("Username", { exact: true })).toHaveCSS("height", "46px");
  await expect(consoleLogin).toHaveCSS("background-image", /linear-gradient.*rgb\(18, 51, 91\)/);
  await expect(consoleLogin).toHaveCSS("min-height", "46px");
  await expect(guest).toHaveCSS("min-height", "52px");
  await expect(guest).toHaveCSS("box-shadow", /rgba\(18, 51, 91, 0.2\)/);
});
