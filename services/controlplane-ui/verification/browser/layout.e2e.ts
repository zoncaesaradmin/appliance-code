import type { Page } from "@playwright/test";
import { accessibility, business, capture, expect, longLocality, noOverflow, test } from "./fixtures";

async function checkFrame(page: Page, title: string | RegExp, wide = false) {
  const main = page.getByRole("main");
  const width = page.viewportSize()!.width;
  const mobile = width === 320;
  const heading = main.getByRole("heading", { level: 1, name: title });
  await expect(heading).toBeVisible();
  await expect(heading).toHaveCSS("font-size", mobile ? "26px" : "36px");
  await expect(heading).toHaveCSS("font-weight", "700");
  await expect(main.locator(".workspace-page").first()).toHaveCSS("row-gap", mobile ? "16px" : "24px");
  await expect(main).toHaveCSS("padding-inline-start", mobile ? "20px" : "56px");
  await expect(main).toHaveCSS("padding-inline-end", mobile ? "20px" : "56px");
  const bounds = await main.evaluate(element => {
    const { paddingLeft, paddingRight } = getComputedStyle(element);
    return { contentWidth: element.clientWidth - parseFloat(paddingLeft) - parseFloat(paddingRight), left: element.getBoundingClientRect().left };
  });
  const measure = mobile ? 280 : wide ? 992 : 736;
  expect(bounds.contentWidth).toBe(measure);
  expect(bounds.left).toBeCloseTo(mobile ? 0 : (width - measure - 112) / 2, 1);
  await noOverflow(page);
}

for (const viewport of [{ width: 320, height: 760 }, { width: 1440, height: 900 }]) {
  test(`customer discovery and service detail share the page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ longName: true, activeOrder: true });
    await page.setViewportSize(viewport);
    await page.goto("/app/offerings");
    await checkFrame(page, "Products & services");
    const back = page.getByRole("link", { name: "Back to Explore" });
    await expect(back).toHaveCount(0);
    const service = page.getByRole("link", { name: "Laundry pickup" });
    await expect(page.getByText(longLocality, { exact: true })).toBeInViewport({ ratio: 1 });
    await expect(service).toBeInViewport({ ratio: 1 });
    expect((await service.boundingBox())!.y).toBeLessThan((await page.getByRole("complementary", { name: "Active order" }).boundingBox())!.y);
    await capture(page, `customer-discovery-layout-${viewport.width}`);
    await service.click();
    await checkFrame(page, /Laundry pickup.*Greenwood Laundry/);
    await accessibility(page);
    await capture(page, `customer-service-layout-${viewport.width}`);
    await expect(back).toBeInViewport({ ratio: 1 });
    await back.press("Enter");
    await expect(page).toHaveURL(/\/app\/offerings$/);
    await expect(page.getByText(longLocality, { exact: true })).toBeVisible();
  });

  test(`provider Menus and Profile share the page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "menus" });
    await page.setViewportSize(viewport);
    await page.goto("/provider/menus");
    await checkFrame(page, "Menus");
    await expect(page.getByRole("heading", { level: 2, name: "Laundry pickup", exact: true })).toHaveCSS("font-size", "18px");
    await expect(page.getByRole("button", { name: "Add item to Laundry pickup" })).toBeInViewport({ ratio: 1 });
    await capture(page, `provider-menus-layout-${viewport.width}`);
    await page.getByRole("button", { name: `${business} account` }).click();
    await page.getByRole("link", { name: "Profile", exact: true }).click();
    await checkFrame(page, "Profile");
    await expect(page.getByRole("button", { name: "Set up Zonity Admin Team" })).toBeInViewport({ ratio: 1 });
    await expect(page.locator("main .workspace-form")).toHaveCSS("width", viewport.width === 320 ? "280px" : "640px");
    await accessibility(page);
    await capture(page, `provider-profile-layout-${viewport.width}`);

    let membership: "none" | "non-resident" | "resident" = "none";
    const managed = { id: "greenwood", name: "Greenwood Residency" };
    const internalProfile = { id: "greenwood-administration", provider_type: "internal", name: "Greenwood Residency Administration", active: true, managed_zonities: [managed] };
    await page.route(url => url.pathname === "/api/provider/v1/provider/eligible-zonities", route => {
      expect(new URL(route.request().url()).search).toBe("");
      return route.fulfill({ json: { zonities: membership === "resident" ? [managed] : [], has_active_membership: membership !== "none" } });
    });
    await page.route(url => url.pathname === "/api/provider/v1/provider/providers", async route => {
      expect(route.request().method()).toBe("POST");
      expect(route.request().postDataJSON()).toEqual({ provider_type: "internal", zonity_id: managed.id });
      await route.fulfill({ status: 201, json: internalProfile });
    });
    await page.route(url => url.pathname === "/api/provider/v1/provider/me" && url.searchParams.get("provider_id") === internalProfile.id, route => route.fulfill({
      json: { user_id: "fixture-staff", providers: [internalProfile], selected_provider_id: internalProfile.id, role: "provider-admin" },
    }));
    await page.getByRole("button", { name: "Set up Zonity Admin Team" }).click();
    await expect(page.getByRole("combobox", { name: "Work type" })).toHaveValue("internal");
    const join = page.getByRole("link", { name: "Find and join a Zonity (new tab)" });
    await expect(join).toHaveAttribute("href", "/app/discover");
    await expect(page.getByRole("button", { name: /current location|choose on map/i })).toHaveCount(0);
    const request = page.getByRole("button", { name: "Request to manage" });
    const checkAgain = page.getByRole("button", { name: "Check again" });
    await expect(request).toBeDisabled();
    await checkAgain.evaluate(button => button.scrollIntoView({ block: "center" }));
    await expect(checkAgain).toBeInViewport({ ratio: 1 });
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-internal-zonity-empty-${viewport.width}`);
    membership = "non-resident";
    await checkAgain.click();
    await expect(page.getByText(/you need an active Resident membership/)).toBeVisible();
    await expect(request).toBeDisabled();
    membership = "resident";
    await checkAgain.click();
    await expect(join).toHaveCount(0);
    await expect(page.getByText(`You are a resident of ${managed.name}.`)).toBeVisible();
    await expect(page.getByRole("combobox", { name: "Zonity where you are a resident" })).toHaveCount(0);
    await expect(checkAgain).toBeFocused();
    await expect(request).toBeEnabled();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-internal-zonity-matched-${viewport.width}`);
    await request.click();
    await expect(page.getByRole("definition").filter({ hasText: "Zonity Admin Team" })).toBeVisible();
  });

  test(`Zonity Admin Team profile keeps the role visible at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange();
    await page.setViewportSize(viewport);
    const zone = { id: "greenwood", name: longLocality };
    const team = { id: "greenwood-team", provider_type: "internal", name: `${zone.name} Administration`, active: true, managed_zonities: [zone] };
    let role = "provider-admin";
    await page.route(url => url.pathname === "/api/provider/v1/provider/me", route => route.fulfill({
      json: { user_id: "fixture-user", providers: [team], selected_provider_id: team.id, role }
    }));
    await page.goto("/provider/profile");
    const trigger = page.getByRole("button", { name: `Admin · ${zone.name} account`, exact: true });
    await expect(trigger).toHaveAttribute("title", `Admin · ${zone.name}`);
    const roleLabel = trigger.getByText("Admin ·", { exact: true });
    await expect(roleLabel).toBeInViewport({ ratio: 1 });
    const name = trigger.getByText(zone.name, { exact: true });
    await expect(name).toHaveCSS("text-overflow", "ellipsis");
    expect(await name.evaluate(element => element.scrollWidth > element.clientWidth)).toBe(true);
    await expect(page.getByRole("definition").filter({ hasText: zone.name })).toBeVisible();
    await expect(page.getByRole("definition").filter({ hasText: "Zonity Admin Team" })).toBeVisible();
    await checkFrame(page, "Profile");
    const become = page.getByRole("button", { name: "Become Provider", exact: true });
    await expect(become).toBeInViewport({ ratio: 1 });
    await accessibility(page);
    await capture(page, `provider-admin-team-profile-${viewport.width}`);

    await trigger.press("Enter");
    await expect(page.getByRole("group", { name: "Account options" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(trigger).toBeFocused();
    await become.click();
    const workType = page.getByRole("combobox", { name: "Work type" });
    await expect(workType).toHaveValue("external");
    await expect(workType.getByRole("option", { name: "Service Provider" })).toBeAttached();
    await expect(page.getByRole("textbox", { name: "Name", exact: true })).toBeVisible();

    role = "provider-operator";
    await page.reload();
    await expect(page.getByRole("button", { name: `Staff · ${zone.name} account`, exact: true })).toBeInViewport({ ratio: 1 });
  });

  test(`operator Overview and Account share the wider page layout at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "overview" });
    await page.setViewportSize(viewport);
    await page.goto("/operator");
    await checkFrame(page, "Overview", true);
    const pending = page.getByRole("region", { name: "Pending requests" });
    const shortcuts = page.getByRole("navigation", { name: "Shortcuts" });
    await expect(pending.getByRole("heading")).toHaveCSS("font-size", "18px");
    await expect(pending).toHaveCSS("row-gap", "12px");
    await expect(pending.getByRole("link", { name: "Open request queue" })).toBeInViewport({ ratio: 1 });
    const queue = (await pending.boundingBox())!;
    const side = (await shortcuts.boundingBox())!;
    if (viewport.width === 320) expect(side.y).toBeGreaterThan(queue.y);
    else {
      expect(side.y).toBeCloseTo(queue.y, 1);
      expect(side.x).toBeGreaterThan(queue.x);
    }
    await capture(page, `operator-overview-layout-${viewport.width}`);
    await page.getByRole("button", { name: "fixture-operator account" }).click();
    await page.getByRole("link", { name: "Change password" }).click();
    await checkFrame(page, "fixture-operator", true);
    await expect(page.getByRole("navigation", { name: "Account sections" }).getByRole("link", { name: "Password", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("heading", { level: 2, name: "Change password", exact: true })).toHaveCSS("font-size", "18px");
    await expect(page.locator("main .workspace-form-width")).toHaveCSS("width", viewport.width === 320 ? "280px" : "640px");
    await accessibility(page);
    await capture(page, `operator-account-layout-${viewport.width}`);
  });
}

for (const viewport of [{ width: 320, height: 760 }, { width: 1440, height: 900 }]) {
  test(`first Service Provider profile save opens the dashboard at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange();
    await page.setViewportSize(viewport);
    const provider = { id: "fixture-provider", name: business, description: "", provider_type: "external", active: true };
    let authenticated = false;
    let created = false;
    let attempts = 0;
    await page.route("**/api/provider/v1/auth/session", route => route.fulfill({
      json: { authenticated, work_type: created ? "service-provider" : "" }
    }));
    await page.route("**/api/provider/v1/auth/otp/challenges", route => route.fulfill({ json: { challenge_id: "fixture-challenge" } }));
    await page.route("**/api/provider/v1/auth/otp/verify", route => {
      authenticated = true;
      return route.fulfill({ json: {} });
    });
    await page.route("**/api/provider/v1/provider/me", route => route.fulfill({
      json: created ? { user_id: "fixture-owner", providers: [provider], selected_provider_id: provider.id, role: "provider-admin" }
        : { user_id: "fixture-owner", providers: [] }
    }));
    await page.route("**/api/provider/v1/provider/providers", route => {
      expect(route.request().method()).toBe("POST");
      expect(route.request().postDataJSON()).toEqual({ name: business, description: "" });
      if (++attempts === 1) return route.fulfill({ status: 503, json: { detail: "Provider setup is unavailable." } });
      created = true;
      return route.fulfill({ status: 201, json: provider });
    });
    await page.route(`**/api/provider/v1/provider/providers/${provider.id}`, route => {
      expect(route.request().method()).toBe("PATCH");
      expect(route.request().postDataJSON()).toEqual({ name: business, description: "Local service" });
      return route.fulfill({ json: { ...provider, description: "Local service" } });
    });

    await page.goto("/provider/login");
    await page.getByLabel("Work mobile number").fill("9876543210");
    await page.getByRole("button", { name: "Send verification code" }).click();
    await page.getByLabel("Six-digit code").fill("123456");
    await page.getByRole("button", { name: "Continue to workspace" }).click();
    await expect(page).toHaveURL(/\/provider\/profile$/);
    await page.getByRole("combobox", { name: "Work type" }).selectOption({ label: "Service Provider" });
    const name = page.getByRole("textbox", { name: "Name", exact: true });
    const save = page.getByRole("button", { name: "Save provider profile" });
    await name.fill(business);
    await save.click();
    await expect(page.getByRole("alert")).toHaveText("Provider setup is unavailable.");
    await expect(page).toHaveURL(/\/provider\/profile$/);
    await expect(name).toHaveValue(business);

    await save.press("Enter");
    await expect(page).toHaveURL(/\/provider$/);
    await expect(page.getByRole("heading", { name: "Dashboard", exact: true })).toBeAttached();
    await expect(page.getByRole("link", { name: "Dashboard", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("main")).toBeFocused();
    await expect(save).toHaveCount(0);
    await expect(page.getByText("No products or services are enabled yet.")).toBeVisible();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-first-save-dashboard-${viewport.width}`);

    await page.getByRole("button", { name: `${business} account` }).click();
    await page.getByRole("link", { name: "Profile" }).click();
    await page.getByLabel("Description (optional)").fill("Local service");
    await page.clock.install();
    await save.click();
    const saved = page.getByRole("status").filter({ hasText: "Provider profile saved." });
    await expect(saved).toBeVisible();
    await expect(saved).not.toHaveClass(/sr-only/);
    await page.clock.fastForward(5000);
    await expect(saved).toHaveClass(/sr-only/);
    await expect(page).toHaveURL(/\/provider\/profile$/);
  });

  test(`Zonity Admin Team setup and billing link use the selected Zonity at ${viewport.width}px`, async ({ page, arrange }) => {
    await arrange();
    await page.setViewportSize(viewport);
    const zone = { id: "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae", name: "Greenwood Residency" };
    const otherZone = { id: "156e69f4-7f43-4de2-858c-2899b92799f9", name: "Terrace Commons", role: "staff" };
    let authenticated = false;
    let enrolled = false;
    let multipleAssignments = false;
    let attempts = 0;
    let directoryWrites = 0;
    const publishedDirectory = { revision: 1, layout: "apartment", premises: [
      { id: "building", code: "SB", units: [
        { id: "first-unit", portion: "001", name: "SB-001" },
        { id: "second-unit", portion: "002", name: "SB-002" }
      ] }
    ] };
    await page.addInitScript(() => {
      Object.assign(window, { ZON_MINI_APPS: [{ id: "bills", title: "Bills", audiences: ["provider", "customer"] }] });
    });
    await page.route("**/api/provider/v1/auth/session", route => route.fulfill({
      json: { authenticated, work_type: enrolled ? "office" : "" }
    }));
    await page.route("**/api/provider/v1/auth/otp/challenges", route => route.fulfill({ json: { challenge_id: "fixture-challenge" } }));
    await page.route("**/api/provider/v1/auth/otp/verify", route => {
      authenticated = true;
      return route.fulfill({ json: {} });
    });
    await page.route("**/api/provider/v1/provider/me", route => route.fulfill({ json: { user_id: "fixture-resident", providers: [] } }));
    await page.route("**/api/provider/v1/office", route => route.fulfill({
      json: {
        work_type: enrolled ? "office" : "", eligible_zonities: enrolled ? [] : [zone], has_active_membership: true,
        zonities: enrolled ? [{ ...zone, role: "admin" }, ...(multipleAssignments ? [otherZone] : [])] : [], apps: ["bills"]
      }
    }));
    await page.route("**/api/provider/v1/office/setup", route => {
      expect(route.request().postDataJSON()).toEqual({ zonity_id: zone.id });
      if (++attempts === 1) return route.fulfill({ status: 503, json: { detail: "Work access is unavailable." } });
      enrolled = true;
      return route.fulfill({ json: { status: "approved" } });
    });
    await page.route("**/api/provider/v1/office/unit-directory?*", route => {
      expect(new URL(route.request().url()).searchParams.get("zonity_id")).toBe(zone.id);
      if (route.request().method() === "PATCH") {
        expect(route.request().postDataJSON()).toEqual({ revision: 0, layout: "apartment", premises: [
          { code: "", units: [{ portion: "001" }, { portion: "002" }] }
        ] });
        directoryWrites++;
      }
      return route.fulfill({ json: directoryWrites ? publishedDirectory : { revision: 0, layout: "", premises: [] } });
    });
    await page.goto("/provider/login");
    await page.getByLabel("Work mobile number").fill("9876543210");
    await page.getByRole("button", { name: "Send verification code" }).click();
    await page.getByLabel("Six-digit code").fill("123456");
    await page.getByRole("button", { name: "Continue to workspace" }).click();
    await expect(page).toHaveURL(/\/provider\/profile$/);
    await checkFrame(page, "Profile");
    const workType = page.getByRole("combobox", { name: "Work type" });
    await expect(workType).toHaveValue("");
    await accessibility(page);
    await capture(page, `provider-first-profile-${viewport.width}`);
    await workType.selectOption({ label: "Service Provider" });
    await expect(page.getByRole("textbox", { name: "Name", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Save provider profile" })).toBeVisible();
    await workType.selectOption({ label: "Zonity Admin Team" });
    await expect(page.getByRole("textbox", { name: "Name", exact: true })).toHaveCount(0);
    await page.getByRole("link", { name: "Set up Zonity Admin Team" }).click();
    await expect(page).toHaveURL(/\/provider\/office$/);
    await expect(page.getByRole("heading", { level: 1, name: "Zonity Admin Team" })).toBeVisible();
    await expect(page.getByRole("link", { name: /Find and join/ })).toHaveCount(0);
    await expect(page.getByText(`You are a resident of ${zone.name}.`)).toBeVisible();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `zonity-office-resident-setup-${viewport.width}`);
    const setup = page.getByRole("button", { name: "Request Admin access" });
    await setup.click();
    await expect(page.getByRole("alert")).toHaveText("Work access is unavailable.");
    await setup.click();
    await expect(page.getByRole("link", { name: "Bills" })).toHaveAttribute("href", `/provider/mini-apps/bills/?zonity_id=${zone.id}`);
    const editor = page.getByRole("region", { name: "Units" });
    await editor.getByRole("combobox", { name: "Layout" }).selectOption("apartment");
    const batch = editor.getByRole("textbox", { name: "New unit codes, one per line" });
    const add = editor.getByRole("button", { name: "Add to list" });
    const publish = editor.getByRole("button", { name: "Publish units" });
    await batch.fill("001");
    await add.click();
    await batch.fill("002");
    await publish.click();
    await expect(batch).toBeFocused();
    expect(directoryWrites).toBe(0);
    await add.click();
    await publish.click();
    await expect(editor.getByText("Units published.")).toBeVisible();
    await editor.getByRole("button", { name: "Review list (2)" }).click();
    await expect(editor.getByText("SB-001", { exact: true })).toBeVisible();
    await expect(editor.getByText("SB-002", { exact: true })).toBeVisible();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `zonity-office-admin-${viewport.width}`);
    await page.goto("/provider");
    await expect(page).toHaveURL(/\/provider\/office$/);
    await expect(page.getByRole("heading", { level: 1, name: "Zonity Admin Team" })).toBeVisible();
    multipleAssignments = true;
    await page.goto(`/provider/office?zonity_id=${otherZone.id}`);
    await expect(page.getByRole("combobox", { name: "Zonity" })).toHaveValue(otherZone.id);
    await expect(page.getByRole("link", { name: "Bills" })).toHaveAttribute("href", `/provider/mini-apps/bills/?zonity_id=${otherZone.id}`);
    await expect(page.getByRole("region", { name: "Units" })).toHaveCount(0);
  });
}
